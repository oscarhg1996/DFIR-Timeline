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

func sendRestoreRequest(
	f incidentAPIFixture,
	identifier string,
	body string,
	token string,
	origin string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		http.MethodPost,
		"http://"+incidentTestHost+
			"/api/incidents/"+identifier+"/restore",
		strings.NewReader(body),
	)

	request.Header.Set(
		"Content-Type", "application/json",
	)

	if token != "" {
		request.Header.Set(
			"Authorization", "Bearer "+token,
		)
	}

	if origin != "" {
		request.Header.Set("Origin", origin)
	}

	response := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		response, request,
	)

	return response
}

func restoreRequestFields(
	t *testing.T,
	f incidentAPIFixture,
) map[string]any {
	t.Helper()

	inspection := decodeRecoveryInspection(
		t,
		recoveryInspectionRequest(f, f.record.ID),
	)

	if len(inspection.Candidates) != 1 ||
		!inspection.Candidates[0].Valid {
		t.Fatal("expected one valid recovery candidate")
	}

	candidate := inspection.Candidates[0]

	return map[string]any{
		"confirm_restore": true,
		"kind":            candidate.Kind,
		"filename":        candidate.Filename,
		"sha256":          candidate.SHA256,
		"current_sha256":  inspection.Current.SHA256,
		"current_problem": inspection.Current.Problem,
	}
}

func submitRestoreRequest(
	t *testing.T,
	f incidentAPIFixture,
	fields map[string]any,
) *httptest.ResponseRecorder {
	t.Helper()

	return sendRestoreRequest(
		f,
		f.record.ID,
		marshalUpdateRequest(t, fields),
		f.token,
		"http://"+incidentTestHost,
	)
}

func requireRestoredIncident(
	t *testing.T,
	f incidentAPIFixture,
	response *httptest.ResponseRecorder,
	revision uint64,
	sourceRevision string,
	preserved bool,
	description string,
) {
	t.Helper()

	requireUpdateStatus(t, response, http.StatusOK)

	var result incidentRestoreResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Record.ID != f.record.ID ||
		result.Record.Revision != revision ||
		result.SourceRevisionExact != sourceRevision ||
		result.OriginalPreserved != preserved ||
		result.Record.Metadata.Description != description {
		t.Fatal("incorrect restoration result")
	}

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.VersionToken != result.VersionToken ||
		saved.Record.Revision != revision ||
		saved.Record.Metadata.Description != description {
		t.Fatal("restored record differs from persisted data")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("missing cache protection")
	}

	if strings.Contains(response.Body.String(), f.directory) ||
		strings.Contains(response.Body.String(), f.name) ||
		strings.Contains(response.Body.String(), "preserved-original-") {
		t.Fatal("physical storage information exposed")
	}
}

func requirePreservedOriginal(
	t *testing.T,
	f incidentAPIFixture,
	original []byte,
) {
	t.Helper()

	matches, err := filepath.Glob(
		filepath.Join(
			f.directory,
			f.name,
			"preserved-original-*.json",
		),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(matches) != 1 {
		t.Fatalf(
			"expected one preserved original, found %d",
			len(matches),
		)
	}

	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != string(original) {
		t.Fatal("preserved original differs from original bytes")
	}
}

func TestIncidentRestoreHistoricalSnapshot(t *testing.T) {
	f := recoveryHistoryFixture(t)

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	fields := restoreRequestFields(t, f)

	response := submitRestoreRequest(t, f, fields)

	requireRestoredIncident(
		t, f, response,
		3, "1", true,
		f.record.Metadata.Description,
	)

	requirePreservedOriginal(t, f, original)

	inspection := decodeRecoveryInspection(
		t,
		recoveryInspectionRequest(f, f.record.ID),
	)

	if inspection.Current.RevisionExact != "3" ||
		len(inspection.Candidates) != 2 {
		t.Fatal("incorrect recovery history after restoration")
	}
}

func TestIncidentRestoreCorruptedCurrent(t *testing.T) {
	f := recoveryHistoryFixture(t)

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	original := []byte("{corrupted synthetic record")

	if err := os.WriteFile(
		path, original, 0600,
	); err != nil {
		t.Fatal(err)
	}

	fields := restoreRequestFields(t, f)

	response := submitRestoreRequest(t, f, fields)

	requireRestoredIncident(
		t, f, response,
		2, "1", true,
		f.record.Metadata.Description,
	)

	requirePreservedOriginal(t, f, original)
}

func TestIncidentRestoreMissingCurrent(t *testing.T) {
	f := recoveryHistoryFixture(t)

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	fields := restoreRequestFields(t, f)

	response := submitRestoreRequest(t, f, fields)

	requireRestoredIncident(
		t, f, response,
		2, "1", false,
		f.record.Metadata.Description,
	)
}

func TestIncidentRestorePendingSave(t *testing.T) {
	configured := newIncidentCreationFixture(t, true)
	f := configured.incidentAPIFixture

	pending := f.record
	pending.Revision++
	pending.Metadata.Description = "Interrupted synthetic save"

	data, err := incident.Encode(pending)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		f.directory,
		f.name,
		".pending-00000000-0000-4000-8000-000000000001.json",
	)

	if err := os.WriteFile(
		path, data, 0600,
	); err != nil {
		t.Fatal(err)
	}

	fields := restoreRequestFields(t, f)

	response := submitRestoreRequest(t, f, fields)

	requireRestoredIncident(
		t, f, response,
		3, "2", true,
		pending.Metadata.Description,
	)

	remaining, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(remaining) != string(data) {
		t.Fatal("pending recovery file was altered")
	}

	var result incidentRestoreResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if !result.Maintenance.Skipped ||
		result.Maintenance.Warning == "" {
		t.Fatal("missing unresolved pending save warning")
	}
}

func TestIncidentRestoreRejectsInvalidRequests(t *testing.T) {
	f := recoveryHistoryFixture(t)

	cases := []struct {
		name   string
		field  string
		value  any
		remove bool
	}{
		{"MissingConfirmation", "confirm_restore", nil, true},
		{"FalseConfirmation", "confirm_restore", false, false},
		{"InvalidKind", "kind", "current", false},
		{"Traversal", "filename", "../incident.json", false},
		{"WindowsTraversal", "filename", `..\incident.json`, false},
		{"AbsolutePath", "filename", `C:\Windows\test.json`, false},
		{"InvalidDigest", "sha256", "invalid", false},
		{"UppercaseDigest", "sha256", strings.Repeat("A", 64), false},
		{"MissingCurrentHash", "current_sha256", nil, true},
		{"MissingCurrentProblem", "current_problem", nil, true},
		{"NullCurrentHash", "current_sha256", nil, false},
		{"InvalidCurrentProblem", "current_problem", "file_unavailable", false},
		{"ControlledField", "revision", 99, false},
		{"IncorrectCasing", "CONFIRM_RESTORE", true, false},
	}

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fields := restoreRequestFields(t, f)

			if tc.remove {
				delete(fields, tc.field)
			} else {
				fields[tc.field] = tc.value
			}

			response := submitRestoreRequest(t, f, fields)

			requireUpdateStatus(
				t, response, http.StatusBadRequest,
			)
		})
	}

	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(saved) != string(original) {
		t.Fatal("invalid requests modified authoritative data")
	}

	matches, err := filepath.Glob(
		filepath.Join(
			f.directory, f.name,
			"preserved-original-*.json",
		),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(matches) != 0 {
		t.Fatal("invalid requests created preserved originals")
	}
}

func TestIncidentRestoreRejectsChangedCurrent(t *testing.T) {
	f := recoveryHistoryFixture(t)

	fields := restoreRequestFields(t, f)

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	changed := []byte("{changed after inspection")

	if err := os.WriteFile(
		path, changed, 0600,
	); err != nil {
		t.Fatal(err)
	}

	response := submitRestoreRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict,
		"recovery_current_changed",
	)

	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(saved) != string(changed) {
		t.Fatal("changed current record was overwritten")
	}
}

func TestIncidentRestoreRejectsChangedCandidate(t *testing.T) {
	f := recoveryHistoryFixture(t)

	fields := restoreRequestFields(t, f)

	changed := f.record
	changed.Metadata.Description = "Changed recovery candidate"

	data, err := incident.Encode(changed)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		f.directory,
		f.name,
		"recovery",
		fields["filename"].(string),
	)

	if err := os.WriteFile(
		path, data, 0600,
	); err != nil {
		t.Fatal(err)
	}

	response := submitRestoreRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict,
		"recovery_candidate_changed",
	)

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Revision != 2 ||
		saved.Record.Metadata.Description != "Second incident revision" {
		t.Fatal("changed recovery candidate was restored")
	}
}

func TestIncidentRestoreRejectsInvalidCandidate(t *testing.T) {
	f := recoveryHistoryFixture(t)

	fields := restoreRequestFields(t, f)

	path := filepath.Join(
		f.directory,
		f.name,
		"recovery",
		fields["filename"].(string),
	)

	if err := os.WriteFile(
		path, []byte("{invalid"), 0600,
	); err != nil {
		t.Fatal(err)
	}

	response := submitRestoreRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict,
		"recovery_candidate_changed",
	)

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Revision != 2 {
		t.Fatal("invalid recovery candidate was restored")
	}
}

func TestIncidentRestoreRequiresAuthentication(t *testing.T) {
	f := recoveryHistoryFixture(t)

	body := marshalUpdateRequest(
		t, restoreRequestFields(t, f),
	)

	for _, token := range []string{
		"",
		strings.Repeat("A", 43),
	} {
		response := sendRestoreRequest(
			f, f.record.ID, body, token,
			"http://"+incidentTestHost,
		)

		requireUpdateStatus(
			t, response, http.StatusUnauthorized,
		)
	}

	f.app.sessions.revokeSession()

	response := sendRestoreRequest(
		f, f.record.ID, body, f.token,
		"http://"+incidentTestHost,
	)

	requireUpdateStatus(
		t, response, http.StatusUnauthorized,
	)

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Revision != 2 {
		t.Fatal("unauthorized restoration modified incident")
	}
}

func TestIncidentRestoreRequiresOrigin(t *testing.T) {
	f := recoveryHistoryFixture(t)

	body := marshalUpdateRequest(
		t, restoreRequestFields(t, f),
	)

	for _, origin := range []string{
		"",
		"null",
		"https://example.invalid",
	} {
		response := sendRestoreRequest(
			f, f.record.ID, body, f.token, origin,
		)

		requireUpdateStatus(
			t, response, http.StatusForbidden,
		)
	}

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Revision != 2 {
		t.Fatal("invalid Origin modified incident")
	}
}

func TestIncidentRestoreRequiresProfile(t *testing.T) {
	configured := newIncidentCreationFixture(t, false)
	f := configured.incidentAPIFixture

	pending := f.record
	pending.Revision++

	data, err := incident.Encode(pending)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		f.directory,
		f.name,
		".pending-00000000-0000-4000-8000-000000000001.json",
	)

	if err := os.WriteFile(
		path, data, 0600,
	); err != nil {
		t.Fatal(err)
	}

	response := submitRestoreRequest(
		t, f, restoreRequestFields(t, f),
	)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict,
		"profile_required",
	)

	requireOriginalRecord(t, configured)
}

func TestIncidentRestoreRejectsReplay(t *testing.T) {
	f := recoveryHistoryFixture(t)

	fields := restoreRequestFields(t, f)

	requireUpdateStatus(
		t,
		submitRestoreRequest(t, f, fields),
		http.StatusOK,
	)

	response := submitRestoreRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict,
		"recovery_current_changed",
	)

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Revision != 3 {
		t.Fatal("replay created an additional revision")
	}
}

func TestIncidentRestoreConcurrentRequests(t *testing.T) {
	f := recoveryHistoryFixture(t)

	body := marshalUpdateRequest(
		t, restoreRequestFields(t, f),
	)

	start := make(chan struct{})

	results := make(
		chan *httptest.ResponseRecorder, 2,
	)

	for range 2 {
		go func() {
			<-start

			results <- sendRestoreRequest(
				f,
				f.record.ID,
				body,
				f.token,
				"http://"+incidentTestHost,
			)
		}()
	}

	close(start)

	successes := 0
	conflicts := 0

	for range 2 {
		response := <-results

		switch response.Code {
		case http.StatusOK:
			successes++

		case http.StatusConflict:
			conflicts++

			var failure incidentErrorResponse

			if err := json.Unmarshal(
				response.Body.Bytes(), &failure,
			); err != nil {
				t.Error(err)
			} else if failure.Code != "recovery_current_changed" {
				t.Error("incorrect concurrent conflict")
			}

		default:
			t.Errorf(
				"unexpected restoration status: %d",
				response.Code,
			)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Fatalf(
			"expected one restoration and one conflict; got %d and %d",
			successes, conflicts,
		)
	}

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Revision != 3 {
		t.Fatal("concurrent restoration created incorrect revision")
	}

	matches, err := filepath.Glob(
		filepath.Join(
			f.directory, f.name,
			"preserved-original-*.json",
		),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(matches) != 1 {
		t.Fatal("concurrent restoration preserved multiple originals")
	}
}

func TestIncidentRestoreStorageUnavailable(t *testing.T) {
	f := recoveryHistoryFixture(t)

	fields := restoreRequestFields(t, f)

	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}

	response := submitRestoreRequest(t, f, fields)

	requireUpdateStatus(
		t, response,
		http.StatusServiceUnavailable,
	)
}

func TestIncidentRestoreRejectsInvalidIdentifier(t *testing.T) {
	f := recoveryHistoryFixture(t)

	body := marshalUpdateRequest(
		t, restoreRequestFields(t, f),
	)

	response := sendRestoreRequest(
		f, "invalid-uuid", body, f.token,
		"http://"+incidentTestHost,
	)

	requireUpdateStatus(
		t, response, http.StatusBadRequest,
	)
}

func TestIncidentRestoreRejectsUnknownIdentifier(t *testing.T) {
	f := recoveryHistoryFixture(t)

	body := marshalUpdateRequest(
		t, restoreRequestFields(t, f),
	)

	response := sendRestoreRequest(
		f,
		"00000000-0000-4000-8000-000000000001",
		body,
		f.token,
		"http://"+incidentTestHost,
	)

	requireUpdateStatus(
		t, response, http.StatusNotFound,
	)
}
