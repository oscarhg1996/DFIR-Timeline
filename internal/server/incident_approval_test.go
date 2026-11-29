package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

func getDuplicateApproval(
	t *testing.T,
	f incidentCreationFixture,
) incidentCreateRequest {
	t.Helper()

	request := incidentCreateRequest{
		Title:      f.record.Metadata.Title,
		CaseNumber: f.record.Metadata.CaseNumber,
	}

	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}

	response := f.validRequest(string(data))

	if response.Code != http.StatusConflict {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	var result incidentDuplicateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Code != "duplicate_incident" ||
		len(result.ConflictFingerprint) != 64 ||
		len(result.Matches) != 1 {
		t.Fatal("invalid duplicate approval response")
	}

	request.ConfirmDuplicate = true
	request.ConflictFingerprint = result.ConflictFingerprint

	return request
}

func submitDuplicateApproval(
	t *testing.T,
	f incidentCreationFixture,
	request incidentCreateRequest,
) int {
	t.Helper()

	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}

	return f.validRequest(string(data)).Code
}

func TestIncidentApprovalSuccess(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := getDuplicateApproval(t, f)

	f.requireCount(t, 1)

	status := submitDuplicateApproval(t, f, request)

	if status != http.StatusCreated {
		t.Fatalf("unexpected status: %d", status)
	}

	f.requireCount(t, 2)
}

func TestIncidentApprovalRequiresConfirmation(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := getDuplicateApproval(t, f)
	request.ConfirmDuplicate = false

	if submitDuplicateApproval(t, f, request) !=
		http.StatusBadRequest {
		t.Fatal("fingerprint accepted without confirmation")
	}

	f.requireCount(t, 1)
}

func TestIncidentApprovalRequiresFingerprint(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := getDuplicateApproval(t, f)
	request.ConflictFingerprint = ""

	if submitDuplicateApproval(t, f, request) !=
		http.StatusBadRequest {
		t.Fatal("confirmation accepted without fingerprint")
	}

	f.requireCount(t, 1)
}

func TestIncidentApprovalRejectsMalformedFingerprint(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := getDuplicateApproval(t, f)

	for _, value := range []string{
		"invalid",
		strings.Repeat("z", 64),
		strings.Repeat("A", 64),
		strings.Repeat("a", 65),
	} {
		request.ConflictFingerprint = value

		if submitDuplicateApproval(t, f, request) !=
			http.StatusBadRequest {
			t.Fatal("invalid fingerprint accepted")
		}
	}

	f.requireCount(t, 1)
}

func TestIncidentApprovalRejectsIncorrectFingerprint(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := getDuplicateApproval(t, f)
	request.ConflictFingerprint = strings.Repeat("0", 64)

	if submitDuplicateApproval(t, f, request) !=
		http.StatusConflict {
		t.Fatal("incorrect fingerprint accepted")
	}

	f.requireCount(t, 1)
}

func TestIncidentApprovalRejectsChangedSubmission(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := getDuplicateApproval(t, f)
	request.Description = "Changed after approval"

	if submitDuplicateApproval(t, f, request) !=
		http.StatusConflict {
		t.Fatal("changed submission accepted")
	}

	f.requireCount(t, 1)
}

func TestIncidentApprovalRejectsNewConflict(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := getDuplicateApproval(t, f)

	record, err := incident.New(
		incident.CreateInput{
			Title:      f.record.Metadata.Title,
			CaseNumber: f.record.Metadata.CaseNumber,
		},
		f.record.Metadata.Investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.store.CreateSeparate(record); err != nil {
		t.Fatal(err)
	}

	if submitDuplicateApproval(t, f, request) !=
		http.StatusConflict {
		t.Fatal("unreviewed conflict accepted")
	}

	f.requireCount(t, 2)
}

func TestIncidentApprovalRejectsReplay(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := getDuplicateApproval(t, f)

	if submitDuplicateApproval(t, f, request) !=
		http.StatusCreated {
		t.Fatal("initial approval failed")
	}

	if submitDuplicateApproval(t, f, request) !=
		http.StatusConflict {
		t.Fatal("replayed approval accepted")
	}

	f.requireCount(t, 2)
}

func TestIncidentApprovalRejectsUnnecessaryApproval(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := getDuplicateApproval(t, f)

	request.Title = "Unrelated Investigation"
	request.CaseNumber = "UNRELATED-001"

	if submitDuplicateApproval(t, f, request) !=
		http.StatusConflict {
		t.Fatal("stale approval accepted")
	}

	f.requireCount(t, 1)
}

func TestIncidentApprovalRejectsRevokedSession(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	request := getDuplicateApproval(t, f)

	f.app.sessions.revokeSession()

	if submitDuplicateApproval(t, f, request) !=
		http.StatusUnauthorized {
		t.Fatal("revoked session retained approval access")
	}

	f.requireCount(t, 1)
}

func TestIncidentApprovalRequiresExactPropertyNames(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	for _, body := range []string{
		`{"TITLE":"Test"}`,
		`{"title":"Test","CASE_NUMBER":"001"}`,
		`{"title":"Test","Confirm_Duplicate":true}`,
		`{"title":"Test","CONFLICT_FINGERPRINT":"test"}`,
	} {
		response := f.validRequest(body)

		if response.Code != http.StatusBadRequest {
			t.Fatal("incorrect property casing accepted")
		}
	}

	f.requireCount(t, 1)
}
