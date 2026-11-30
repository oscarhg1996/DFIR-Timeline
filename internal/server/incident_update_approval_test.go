package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

func requireUpdateApprovalCode(
	t *testing.T,
	status int,
	body []byte,
	expectedStatus int,
	expectedCode string,
) {
	t.Helper()

	if status != expectedStatus {
		t.Fatalf(
			"expected %d, received %d: %s",
			expectedStatus, status, body,
		)
	}

	var result incidentErrorResponse

	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}

	if result.Code != expectedCode {
		t.Fatalf(
			"expected %s, received %s",
			expectedCode, result.Code,
		)
	}
}

func updateHTTPApprovalFixture(
	t *testing.T,
) (incidentCreationFixture, map[string]any, string) {
	t.Helper()

	f := newIncidentCreationFixture(t, true)

	other, err := incident.New(
		incident.CreateInput{
			Title:           "Update Approval Target",
			CaseNumber:      "APPROVAL-001",
			DisplayTimezone: "UTC",
		},
		f.record.Metadata.Investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.store.Create(other); err != nil {
		t.Fatal(err)
	}

	fields := updateRequestFields(t, f.record)

	fields["title"] = other.Metadata.Title
	fields["case_number"] = other.Metadata.CaseNumber

	response := submitUpdateRequest(t, f, fields)

	requireUpdateStatus(t, response, http.StatusConflict)

	var duplicate incidentDuplicateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &duplicate,
	); err != nil {
		t.Fatal(err)
	}

	if duplicate.Code != "duplicate_incident" ||
		len(duplicate.ConflictFingerprint) != 64 ||
		len(duplicate.Matches) != 1 ||
		duplicate.Matches[0].IncidentID != other.ID ||
		!duplicate.Matches[0].TitleMatches ||
		!duplicate.Matches[0].CaseNumberMatches {
		t.Fatal("invalid duplicate warning")
	}

	requireOriginalRecord(t, f)

	fields["confirm_duplicate"] = true
	fields["conflict_fingerprint"] =
		duplicate.ConflictFingerprint

	return f, fields, duplicate.ConflictFingerprint
}

func TestIncidentUpdateApprovalSuccess(t *testing.T) {
	f, fields, _ := updateHTTPApprovalFixture(t)

	response := submitUpdateRequest(t, f, fields)

	requireUpdateStatus(t, response, http.StatusOK)

	var result incidentUpdateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Record.Revision != f.record.Revision+1 ||
		result.Record.Metadata.Title != fields["title"] ||
		result.Record.Metadata.CaseNumber != fields["case_number"] {
		t.Fatal("approved update not persisted")
	}

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.VersionToken != result.VersionToken {
		t.Fatal("persisted version differs from response")
	}

	f.requireCount(t, 2)
}

func TestIncidentUpdateApprovalRequiresConfirmation(t *testing.T) {
	f, fields, _ := updateHTTPApprovalFixture(t)

	fields["confirm_duplicate"] = false

	response := submitUpdateRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusBadRequest, "invalid_approval",
	)

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateApprovalRequiresFingerprint(t *testing.T) {
	f, fields, _ := updateHTTPApprovalFixture(t)

	delete(fields, "conflict_fingerprint")

	response := submitUpdateRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusBadRequest, "invalid_approval",
	)

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateApprovalRejectsMalformedFingerprint(t *testing.T) {
	f, fields, _ := updateHTTPApprovalFixture(t)

	for _, value := range []any{
		"invalid",
		strings.Repeat("z", 64),
		strings.Repeat("A", 64),
		strings.Repeat("a", 65),
		true,
		nil,
	} {
		fields["conflict_fingerprint"] = value

		response := submitUpdateRequest(t, f, fields)

		requireUpdateStatus(
			t, response, http.StatusBadRequest,
		)
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateApprovalRejectsWrongFingerprint(t *testing.T) {
	f, fields, original := updateHTTPApprovalFixture(t)

	fields["conflict_fingerprint"] = strings.Repeat("0", 64)

	response := submitUpdateRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict, "duplicate_incident",
	)

	var duplicate incidentDuplicateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &duplicate,
	); err != nil {
		t.Fatal(err)
	}

	if duplicate.ConflictFingerprint != original {
		t.Fatal("incorrect replacement fingerprint")
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateApprovalRejectsChangedSubmission(t *testing.T) {
	f, fields, original := updateHTTPApprovalFixture(t)

	fields["description"] = "Unreviewed modification"

	response := submitUpdateRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict, "duplicate_incident",
	)

	var duplicate incidentDuplicateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &duplicate,
	); err != nil {
		t.Fatal(err)
	}

	if len(duplicate.ConflictFingerprint) != 64 ||
		duplicate.ConflictFingerprint == original {
		t.Fatal("changed submission retained old approval")
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateApprovalRejectsNewConflict(t *testing.T) {
	f, fields, original := updateHTTPApprovalFixture(t)

	other, err := incident.New(
		incident.CreateInput{
			Title:           fields["title"].(string),
			CaseNumber:      fields["case_number"].(string),
			DisplayTimezone: "UTC",
		},
		f.record.Metadata.Investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.store.CreateSeparate(other); err != nil {
		t.Fatal(err)
	}

	response := submitUpdateRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict, "duplicate_incident",
	)

	var duplicate incidentDuplicateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &duplicate,
	); err != nil {
		t.Fatal(err)
	}

	if len(duplicate.Matches) != 2 ||
		len(duplicate.ConflictFingerprint) != 64 ||
		duplicate.ConflictFingerprint == original {
		t.Fatal("new conflict did not invalidate approval")
	}

	requireOriginalRecord(t, f)
	f.requireCount(t, 3)
}

func TestIncidentUpdateApprovalRejectsReplay(t *testing.T) {
	f, fields, _ := updateHTTPApprovalFixture(t)

	requireUpdateStatus(
		t,
		submitUpdateRequest(t, f, fields),
		http.StatusOK,
	)

	response := submitUpdateRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict, "revision_conflict",
	)

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Revision != f.record.Revision+1 {
		t.Fatal("replay created an additional revision")
	}
}

func TestIncidentUpdateApprovalRejectsUnnecessaryApproval(t *testing.T) {
	f, fields, _ := updateHTTPApprovalFixture(t)

	fields["title"] = f.record.Metadata.Title
	fields["case_number"] = f.record.Metadata.CaseNumber
	fields["description"] = "Non-conflicting modification"

	response := submitUpdateRequest(t, f, fields)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict, "duplicate_conflict_changed",
	)

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateApprovalRejectsRevokedSession(t *testing.T) {
	f, fields, _ := updateHTTPApprovalFixture(t)

	f.app.sessions.revokeSession()

	response := submitUpdateRequest(t, f, fields)

	requireUpdateStatus(
		t, response, http.StatusUnauthorized,
	)

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateApprovalRejectsCrossIncidentReuse(t *testing.T) {
	f, fields, fingerprint := updateHTTPApprovalFixture(t)

	third, err := incident.New(
		incident.CreateInput{
			Title:           "Third Investigation",
			CaseNumber:      "THIRD-001",
			DisplayTimezone: "UTC",
		},
		f.record.Metadata.Investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.store.Create(third); err != nil {
		t.Fatal(err)
	}

	otherFields := updateRequestFields(t, third)

	otherFields["title"] = fields["title"]
	otherFields["case_number"] = fields["case_number"]
	otherFields["confirm_duplicate"] = true
	otherFields["conflict_fingerprint"] = fingerprint

	response := sendUpdateRequest(
		f,
		third.ID,
		marshalUpdateRequest(t, otherFields),
		f.token,
		"http://"+incidentTestHost,
		"application/json",
	)

	requireUpdateApprovalCode(
		t, response.Code, response.Body.Bytes(),
		http.StatusConflict, "duplicate_incident",
	)

	saved, err := f.store.LoadByID(third.ID)
	if err != nil {
		t.Fatal(err)
	}

	originalVersion, err := incident.RecordVersion(third)
	if err != nil {
		t.Fatal(err)
	}

	if saved.VersionToken != originalVersion {
		t.Fatal("cross-incident approval modified another record")
	}

	requireOriginalRecord(t, f)
}

func TestIncidentUpdateApprovalConcurrentSubmissions(t *testing.T) {
	f, fields, _ := updateHTTPApprovalFixture(t)

	body := marshalUpdateRequest(t, fields)

	start := make(chan struct{})

	type outcome struct {
		status int
		body   []byte
	}

	results := make(chan outcome, 2)

	for range 2 {
		go func() {
			<-start

			response := sendUpdateRequest(
				f,
				f.record.ID,
				body,
				f.token,
				"http://"+incidentTestHost,
				"application/json",
			)

			results <- outcome{
				status: response.Code,
				body:   response.Body.Bytes(),
			}
		}()
	}

	close(start)

	successes := 0
	conflicts := 0

	for range 2 {
		result := <-results

		switch result.status {
		case http.StatusOK:
			successes++

		case http.StatusConflict:
			conflicts++

			var failure incidentErrorResponse

			if err := json.Unmarshal(
				result.body, &failure,
			); err != nil {
				t.Error(err)
			} else if failure.Code != "revision_conflict" {
				t.Error("incorrect concurrent conflict code")
			}

		default:
			t.Errorf(
				"unexpected HTTP status: %d",
				result.status,
			)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Fatalf(
			"expected one success and one conflict; got %d and %d",
			successes, conflicts,
		)
	}

	saved, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if saved.Record.Revision != f.record.Revision+1 ||
		saved.Record.Metadata.Title != fields["title"] ||
		saved.Record.Metadata.CaseNumber != fields["case_number"] {
		t.Fatal("incorrect persisted record")
	}

	f.requireCount(t, 2)
}
