package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

func recoveryInspectionRequest(
	f incidentAPIFixture,
	identifier string,
) *httptest.ResponseRecorder {
	return f.request(
		http.MethodGet,
		"/api/incidents/"+identifier+"/recovery",
		f.token,
		incidentTestHost,
		"",
	)
}

func decodeRecoveryInspection(
	t *testing.T,
	response *httptest.ResponseRecorder,
) incidentRecoveryResponse {
	t.Helper()

	requireUpdateStatus(t, response, http.StatusOK)

	var result incidentRecoveryResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	return result
}

func recoveryHistoryFixture(
	t *testing.T,
) incidentAPIFixture {
	t.Helper()

	f := newIncidentCreationFixture(t, true)

	fields := updateRequestFields(t, f.record)
	fields["description"] = "Second incident revision"

	response := submitUpdateRequest(t, f, fields)

	requireUpdateStatus(t, response, http.StatusOK)

	return f.incidentAPIFixture
}

func TestIncidentRecoveryInspectionHealthy(t *testing.T) {
	f := newIncidentAPIFixture(t)

	response := recoveryInspectionRequest(
		f, f.record.ID,
	)

	result := decodeRecoveryInspection(t, response)

	if result.IncidentID != f.record.ID ||
		!result.Current.Valid ||
		result.Current.Kind != incident.RecoveryCurrent ||
		result.Current.RevisionExact != "1" ||
		len(result.Current.SHA256) != 64 {
		t.Fatal("incorrect current incident inspection")
	}

	if result.Candidates == nil ||
		len(result.Candidates) != 0 {
		t.Fatal("incorrect initial recovery candidates")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("missing cache protection")
	}

	if strings.Contains(response.Body.String(), f.directory) ||
		strings.Contains(response.Body.String(), f.name) {
		t.Fatal("physical storage path exposed")
	}

	if strings.Contains(response.Body.String(), `"record":`) {
		t.Fatal("complete historical record exposed")
	}
}

func TestIncidentRecoveryInspectionSnapshots(t *testing.T) {
	f := recoveryHistoryFixture(t)

	result := decodeRecoveryInspection(
		t,
		recoveryInspectionRequest(f, f.record.ID),
	)

	if !result.Current.Valid ||
		result.Current.RevisionExact != "2" {
		t.Fatal("incorrect current revision")
	}

	if len(result.Candidates) != 1 {
		t.Fatal("expected one historical snapshot")
	}

	candidate := result.Candidates[0]

	if !candidate.Valid ||
		candidate.Kind != incident.RecoverySnapshot ||
		candidate.RevisionExact != "1" ||
		candidate.Filename != "revision-000001.json" ||
		len(candidate.SHA256) != 64 {
		t.Fatal("incorrect historical snapshot")
	}
}

func TestIncidentRecoveryInspectionCorruptedCurrent(t *testing.T) {
	f := recoveryHistoryFixture(t)

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	original := []byte("{invalid")

	if err := os.WriteFile(
		path, original, 0600,
	); err != nil {
		t.Fatal(err)
	}

	result := decodeRecoveryInspection(
		t,
		recoveryInspectionRequest(f, f.record.ID),
	)

	if result.Current.Valid ||
		result.Current.Problem != "invalid_record" ||
		result.Current.RevisionExact != "" ||
		len(result.Current.SHA256) != 64 {
		t.Fatal("incorrect corrupted incident classification")
	}

	if len(result.Candidates) != 1 ||
		!result.Candidates[0].Valid {
		t.Fatal("valid recovery snapshot unavailable")
	}

	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(saved) != string(original) {
		t.Fatal("inspection modified corrupted original")
	}
}

func TestIncidentRecoveryInspectionMissingCurrent(t *testing.T) {
	f := recoveryHistoryFixture(t)

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	result := decodeRecoveryInspection(
		t,
		recoveryInspectionRequest(f, f.record.ID),
	)

	if result.Current.Valid ||
		result.Current.Problem != "file_missing" ||
		result.Current.SHA256 != "" ||
		result.Current.RevisionExact != "" {
		t.Fatal("incorrect missing incident classification")
	}

	if len(result.Candidates) != 1 ||
		!result.Candidates[0].Valid {
		t.Fatal("historical snapshot unavailable")
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("inspection recreated missing incident")
	}
}

func TestIncidentRecoveryInspectionPendingSave(t *testing.T) {
	f := newIncidentAPIFixture(t)

	pending := f.record
	pending.Revision++
	pending.Metadata.Description = "Interrupted save"

	data, err := incident.Encode(pending)
	if err != nil {
		t.Fatal(err)
	}

	filename := ".pending-00000000-0000-4000-8000-000000000001.json"

	path := filepath.Join(
		f.directory, f.name, filename,
	)

	if err := os.WriteFile(
		path, data, 0600,
	); err != nil {
		t.Fatal(err)
	}

	result := decodeRecoveryInspection(
		t,
		recoveryInspectionRequest(f, f.record.ID),
	)

	if !result.Current.Valid ||
		result.Current.RevisionExact != "1" ||
		len(result.Candidates) != 1 {
		t.Fatal("incorrect pending save inspection")
	}

	candidate := result.Candidates[0]

	if !candidate.Valid ||
		candidate.Kind != incident.RecoveryPending ||
		candidate.RevisionExact != "2" ||
		candidate.Filename != filename {
		t.Fatal("pending save incorrectly classified")
	}

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Revision != 1 {
		t.Fatal("inspection automatically promoted pending save")
	}

	remaining, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(remaining) != string(data) {
		t.Fatal("inspection modified pending save")
	}
}

func TestIncidentRecoveryInspectionInvalidSnapshot(t *testing.T) {
	f := newIncidentAPIFixture(t)

	path := filepath.Join(
		f.directory,
		f.name,
		"recovery",
		"revision-000001.json",
	)

	original := []byte("{invalid")

	if err := os.WriteFile(
		path, original, 0600,
	); err != nil {
		t.Fatal(err)
	}

	result := decodeRecoveryInspection(
		t,
		recoveryInspectionRequest(f, f.record.ID),
	)

	if len(result.Candidates) != 1 {
		t.Fatal("invalid snapshot was not reported")
	}

	candidate := result.Candidates[0]

	if candidate.Valid ||
		candidate.Problem != "invalid_record" ||
		candidate.RevisionExact != "" {
		t.Fatal("incorrect invalid snapshot classification")
	}

	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(saved) != string(original) {
		t.Fatal("inspection altered invalid recovery snapshot")
	}
}

func TestIncidentRecoveryInspectionRequiresAuthentication(t *testing.T) {
	f := newIncidentAPIFixture(t)

	path := "/api/incidents/" + f.record.ID + "/recovery"

	for _, token := range []string{
		"",
		strings.Repeat("A", 43),
	} {
		response := f.request(
			http.MethodGet,
			path,
			token,
			incidentTestHost,
			"",
		)

		requireUpdateStatus(
			t, response, http.StatusUnauthorized,
		)

		if strings.Contains(
			response.Body.String(),
			f.record.Metadata.Title,
		) {
			t.Fatal("unauthenticated recovery disclosure")
		}
	}
}

func TestIncidentRecoveryInspectionRejectsForeignOrigin(t *testing.T) {
	f := newIncidentAPIFixture(t)

	response := f.request(
		http.MethodGet,
		"/api/incidents/"+f.record.ID+"/recovery",
		f.token,
		incidentTestHost,
		"https://example.invalid",
	)

	requireUpdateStatus(
		t, response, http.StatusForbidden,
	)
}

func TestIncidentRecoveryInspectionRejectsInvalidID(t *testing.T) {
	f := newIncidentAPIFixture(t)

	response := recoveryInspectionRequest(
		f, "invalid-uuid",
	)

	requireUpdateStatus(
		t, response, http.StatusBadRequest,
	)
}

func TestIncidentRecoveryInspectionUnknownID(t *testing.T) {
	f := newIncidentAPIFixture(t)

	response := recoveryInspectionRequest(
		f,
		"00000000-0000-4000-8000-000000000001",
	)

	requireUpdateStatus(
		t, response, http.StatusNotFound,
	)
}

func TestIncidentRecoveryInspectionIdentityConflict(t *testing.T) {
	f := newIncidentAPIFixture(t)

	duplicate := filepath.Join(
		f.directory,
		"Duplicate-"+f.record.ID,
	)

	if err := os.Mkdir(
		duplicate, 0700,
	); err != nil {
		t.Fatal(err)
	}

	response := recoveryInspectionRequest(
		f, f.record.ID,
	)

	requireUpdateApprovalCode(
		t,
		response.Code,
		response.Body.Bytes(),
		http.StatusConflict,
		"identity_conflict",
	)
}

func TestIncidentRecoveryInspectionClosedStore(t *testing.T) {
	f := newIncidentAPIFixture(t)

	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}

	response := recoveryInspectionRequest(
		f, f.record.ID,
	)

	requireUpdateStatus(
		t, response, http.StatusServiceUnavailable,
	)
}

func TestIncidentRecoveryInspectionRejectsRevokedSession(t *testing.T) {
	f := newIncidentAPIFixture(t)

	f.app.sessions.revokeSession()

	response := recoveryInspectionRequest(
		f, f.record.ID,
	)

	requireUpdateStatus(
		t, response, http.StatusUnauthorized,
	)
}

func TestIncidentRecoveryInspectionRejectsMutation(t *testing.T) {
	f := recoveryHistoryFixture(t)

	for _, method := range []string{
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
	} {
		response := f.request(
			method,
			"/api/incidents/"+f.record.ID+"/recovery",
			f.token,
			incidentTestHost,
			"http://"+incidentTestHost,
		)

		requireUpdateStatus(
			t, response, http.StatusMethodNotAllowed,
		)
	}

	result := decodeRecoveryInspection(
		t,
		recoveryInspectionRequest(f, f.record.ID),
	)

	if result.Current.RevisionExact != "2" ||
		len(result.Candidates) != 1 ||
		result.Candidates[0].RevisionExact != "1" {
		t.Fatal("unsupported mutation changed recovery state")
	}
}
