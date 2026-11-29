package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

func updateRequestFields(
	t *testing.T,
	record incident.Incident,
) map[string]any {
	t.Helper()

	version, err := incident.RecordVersion(record)
	if err != nil {
		t.Fatal(err)
	}

	return map[string]any{
		"expected_revision": strconv.FormatUint(
			record.Revision, 10,
		),
		"expected_version": version,
		"title":            record.Metadata.Title,
		"case_number":      record.Metadata.CaseNumber,
		"description":      record.Metadata.Description,
		"severity":         record.Metadata.Severity,
		"status":           record.Metadata.Status,
		"disposition":      record.Metadata.Disposition,
		"display_timezone": record.Settings.DisplayTimezone,
	}
}

func marshalUpdateRequest(
	t *testing.T,
	fields map[string]any,
) string {
	t.Helper()

	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func sendUpdateRequest(
	f incidentCreationFixture,
	identifier string,
	body string,
	token string,
	origin string,
	contentType string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		http.MethodPut,
		"http://"+incidentTestHost+"/api/incidents/"+identifier,
		strings.NewReader(body),
	)

	if token != "" {
		request.Header.Set(
			"Authorization", "Bearer "+token,
		)
	}

	if origin != "" {
		request.Header.Set("Origin", origin)
	}

	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	response := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		response, request,
	)

	return response
}

func submitUpdateRequest(
	t *testing.T,
	f incidentCreationFixture,
	fields map[string]any,
) *httptest.ResponseRecorder {
	t.Helper()

	return sendUpdateRequest(
		f,
		f.record.ID,
		marshalUpdateRequest(t, fields),
		f.token,
		"http://"+incidentTestHost,
		"application/json",
	)
}

func requireUpdateStatus(
	t *testing.T,
	response *httptest.ResponseRecorder,
	expected int,
) {
	t.Helper()

	if response.Code != expected {
		t.Fatalf(
			"expected %d, received %d: %s",
			expected,
			response.Code,
			response.Body.String(),
		)
	}
}

func requireOriginalRecord(
	t *testing.T,
	f incidentCreationFixture,
) {
	t.Helper()

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	expected, err := incident.RecordVersion(f.record)
	if err != nil {
		t.Fatal(err)
	}

	if saved.VersionToken != expected {
		t.Fatal("rejected request modified the incident")
	}
}

func TestIncidentUpdateSuccess(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	fields := updateRequestFields(t, f.record)

	fields["title"] = "Updated Investigation"
	fields["case_number"] = "UPDATED-001"
	fields["description"] = "Updated synthetic findings"
	fields["severity"] = "high"
	fields["status"] = "in_progress"
	fields["disposition"] = "true_positive"
	fields["display_timezone"] = "America/New_York"

	response := submitUpdateRequest(t, f, fields)

	requireUpdateStatus(t, response, http.StatusOK)

	var result incidentUpdateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Record.Revision != f.record.Revision+1 ||
		result.RevisionExact != strconv.FormatUint(
			f.record.Revision+1, 10,
		) {
		t.Fatal("incorrect revision")
	}

	if result.Record.Metadata.Title != "Updated Investigation" ||
		result.Record.Metadata.CaseNumber != "UPDATED-001" ||
		result.Record.Metadata.Description != "Updated synthetic findings" ||
		result.Record.Metadata.Severity != "high" ||
		result.Record.Metadata.Status != "in_progress" ||
		result.Record.Metadata.Disposition != "true_positive" ||
		result.Record.Settings.DisplayTimezone != "America/New_York" {
		t.Fatal("incorrect updated metadata")
	}

	if result.Record.ID != f.record.ID ||
		!result.Record.CreatedAt.Equal(f.record.CreatedAt) ||
		result.Record.Metadata.Investigator !=
			f.record.Metadata.Investigator {
		t.Fatal("immutable incident metadata changed")
	}

	if result.Maintenance.Warning != "" {
		t.Fatal(result.Maintenance.Warning)
	}

	persisted, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if persisted.VersionToken != result.VersionToken {
		t.Fatal("persisted version differs from response")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("missing cache protection")
	}
}

func TestIncidentUpdateUnchanged(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	response := submitUpdateRequest(
		t, f, updateRequestFields(t, f.record),
	)

	requireUpdateStatus(t, response, http.StatusOK)

	var result incidentUpdateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Record.Revision != f.record.Revision ||
		!result.Maintenance.Skipped {
		t.Fatal("unchanged request created unnecessary revision")
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRequiresAuthentication(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	body := marshalUpdateRequest(
		t, updateRequestFields(t, f.record),
	)

	for _, token := range []string{
		"",
		strings.Repeat("A", 43),
	} {
		response := sendUpdateRequest(
			f, f.record.ID, body, token,
			"http://"+incidentTestHost,
			"application/json",
		)

		requireUpdateStatus(
			t, response, http.StatusUnauthorized,
		)
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRequiresOrigin(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	body := marshalUpdateRequest(
		t, updateRequestFields(t, f.record),
	)

	for _, origin := range []string{
		"",
		"null",
		"https://example.invalid",
	} {
		response := sendUpdateRequest(
			f, f.record.ID, body, f.token,
			origin, "application/json",
		)

		requireUpdateStatus(
			t, response, http.StatusForbidden,
		)
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRequiresProfile(t *testing.T) {
	f := newIncidentCreationFixture(t, false)

	response := submitUpdateRequest(
		t, f, updateRequestFields(t, f.record),
	)

	requireUpdateStatus(t, response, http.StatusConflict)

	var result incidentErrorResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Code != "profile_required" {
		t.Fatal("incorrect profile error")
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRejectsMissingFields(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	required := []string{
		"expected_revision",
		"expected_version",
		"title",
		"case_number",
		"description",
		"severity",
		"status",
		"disposition",
		"display_timezone",
	}

	for _, name := range required {
		fields := updateRequestFields(t, f.record)

		delete(fields, name)

		response := submitUpdateRequest(t, f, fields)

		requireUpdateStatus(
			t, response, http.StatusBadRequest,
		)
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRejectsInvalidRevision(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	for _, value := range []any{
		"",
		"0",
		"-1",
		"01",
		"+1",
		"1.0",
		"1e3",
		"18446744073709551616",
		1,
		nil,
	} {
		fields := updateRequestFields(t, f.record)
		fields["expected_revision"] = value

		response := submitUpdateRequest(t, f, fields)

		requireUpdateStatus(
			t, response, http.StatusBadRequest,
		)
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRejectsMalformedVersion(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	for _, value := range []string{
		"",
		"invalid",
		strings.Repeat("z", 64),
		strings.Repeat("A", 64),
		strings.Repeat("a", 65),
	} {
		fields := updateRequestFields(t, f.record)
		fields["expected_version"] = value

		response := submitUpdateRequest(t, f, fields)

		requireUpdateStatus(
			t, response, http.StatusBadRequest,
		)
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRejectsStaleRevision(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	fields := updateRequestFields(t, f.record)
	fields["description"] = "First accepted modification"

	requireUpdateStatus(
		t,
		submitUpdateRequest(t, f, fields),
		http.StatusOK,
	)

	fields["description"] = "Rejected stale modification"

	response := submitUpdateRequest(t, f, fields)

	requireUpdateStatus(t, response, http.StatusConflict)

	var result incidentRevisionConflictResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Code != "revision_conflict" ||
		result.ExpectedRevision != strconv.FormatUint(
			f.record.Revision, 10,
		) ||
		result.CurrentRevision != strconv.FormatUint(
			f.record.Revision+1, 10,
		) {
		t.Fatal("incorrect revision conflict response")
	}

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Metadata.Description !=
		"First accepted modification" {
		t.Fatal("stale request overwrote newer data")
	}
}

func TestIncidentUpdateRejectsWrongVersion(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	fields := updateRequestFields(t, f.record)
	fields["expected_version"] = strings.Repeat("0", 64)

	response := submitUpdateRequest(t, f, fields)

	requireUpdateStatus(t, response, http.StatusConflict)

	var result incidentErrorResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Code != "version_conflict" {
		t.Fatal("incorrect content version conflict")
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRejectsControlledFields(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	for _, name := range []string{
		"incident_id",
		"revision",
		"schema_version",
		"created_at",
		"updated_at",
		"investigator",
		"storage_path",
		"allow_duplicate",
		"confirm_duplicate",
		"conflict_fingerprint",
		"TITLE",
	} {
		fields := updateRequestFields(t, f.record)
		fields[name] = "unexpected"

		response := submitUpdateRequest(t, f, fields)

		requireUpdateStatus(
			t, response, http.StatusBadRequest,
		)
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRejectsInvalidMetadata(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	invalid := map[string]any{
		"title":            "",
		"severity":         "invalid",
		"status":           "invalid",
		"disposition":      "invalid",
		"display_timezone": "Invalid/Timezone",
		"description":      strings.Repeat("A", 20001),
		"case_number":      strings.Repeat("B", 101),
	}

	for name, value := range invalid {
		fields := updateRequestFields(t, f.record)
		fields[name] = value

		response := submitUpdateRequest(t, f, fields)

		requireUpdateStatus(
			t, response, http.StatusBadRequest,
		)
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRejectsInvalidIdentifier(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	body := marshalUpdateRequest(
		t, updateRequestFields(t, f.record),
	)

	response := sendUpdateRequest(
		f, "invalid-uuid", body, f.token,
		"http://"+incidentTestHost,
		"application/json",
	)

	requireUpdateStatus(t, response, http.StatusBadRequest)

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRejectsUnknownIdentifier(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	body := marshalUpdateRequest(
		t, updateRequestFields(t, f.record),
	)

	response := sendUpdateRequest(
		f,
		"00000000-0000-4000-8000-000000000001",
		body, f.token,
		"http://"+incidentTestHost,
		"application/json",
	)

	requireUpdateStatus(t, response, http.StatusNotFound)

	requireOriginalRecord(t, f)
}

func TestIncidentUpdatePreservesCorruptedRecord(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	path := filepath.Join(
		f.directory, f.name, "incident.json",
	)

	original := []byte("{invalid")

	if err := os.WriteFile(
		path, original, 0600,
	); err != nil {
		t.Fatal(err)
	}

	response := submitUpdateRequest(
		t, f, updateRequestFields(t, f.record),
	)

	requireUpdateStatus(t, response, http.StatusConflict)

	var result incidentErrorResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Code != "recovery_required" {
		t.Fatal("incorrect recovery response")
	}

	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(saved) != string(original) {
		t.Fatal("corrupted original was overwritten")
	}
}

func TestIncidentUpdateRejectsDuplicateMetadata(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	second, err := incident.New(
		incident.CreateInput{
			Title:           "Separate Investigation",
			CaseNumber:      "SECOND-001",
			DisplayTimezone: "UTC",
		},
		f.record.Metadata.Investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.store.Create(second); err != nil {
		t.Fatal(err)
	}

	fields := updateRequestFields(t, f.record)
	fields["title"] = second.Metadata.Title

	response := submitUpdateRequest(t, f, fields)

	requireUpdateStatus(t, response, http.StatusConflict)

	var result incidentDuplicateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Code != "duplicate_incident" ||
		len(result.Matches) != 1 ||
		!result.Matches[0].TitleMatches {
		t.Fatal("incorrect duplicate warning")
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateRejectsRevokedSession(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	f.app.sessions.revokeSession()

	response := submitUpdateRequest(
		t, f, updateRequestFields(t, f.record),
	)

	requireUpdateStatus(t, response, http.StatusUnauthorized)

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateStorageUnavailable(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}

	response := submitUpdateRequest(
		t, f, updateRequestFields(t, f.record),
	)

	requireUpdateStatus(
		t, response, http.StatusServiceUnavailable,
	)
}

func TestIncidentUpdateConcurrentRequests(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	descriptions := []string{
		"Concurrent HTTP modification A",
		"Concurrent HTTP modification B",
	}

	start := make(chan struct{})

	type outcome struct {
		description string
		status      int
	}

	results := make(chan outcome, 2)

	for _, description := range descriptions {
		fields := updateRequestFields(t, f.record)
		fields["description"] = description

		body := marshalUpdateRequest(t, fields)

		go func(description, body string) {
			<-start

			response := sendUpdateRequest(
				f, f.record.ID, body, f.token,
				"http://"+incidentTestHost,
				"application/json",
			)

			results <- outcome{
				description: description,
				status:      response.Code,
			}
		}(description, body)
	}

	close(start)

	successes := 0
	conflicts := 0
	winningDescription := ""

	for range descriptions {
		result := <-results

		switch result.status {
		case http.StatusOK:
			successes++
			winningDescription = result.description

		case http.StatusConflict:
			conflicts++

		default:
			t.Errorf("unexpected HTTP status: %d", result.status)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Fatalf(
			"expected one save and one conflict; got %d and %d",
			successes, conflicts,
		)
	}

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Revision != f.record.Revision+1 ||
		saved.Record.Metadata.Description != winningDescription {
		t.Fatal("concurrent requests produced incorrect saved record")
	}
}
