package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestEvidenceAccessVerification(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	added := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			timelineInput(initial),
			[]syntheticUpload{
				{"Email.txt", "Synthetic evidence"},
			},
		),
		http.StatusCreated,
	)

	event := added.Events[0]
	attachment := event.Attachments[0]

	verifyPath := path +
		"/events/" + event.ID +
		"/attachments/" + attachment.ID +
		"/verify"

	fields := map[string]any{
		"expected_version": added.VersionToken,
	}

	response := timelineHTTP(
		f, "POST", verifyPath,
		marshalUpdateRequest(t, fields),
	)

	requireUpdateStatus(t, response, 200)

	var result struct {
		Verified     bool   `json:"verified"`
		AttachmentID string `json:"attachment_id"`
	}

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if !result.Verified ||
		result.AttachmentID != attachment.ID {
		t.Fatal("incorrect verification response")
	}

	// Verification must not change the event timeline.
	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if current.VersionToken != added.VersionToken ||
		current.AuditCount != added.AuditCount {
		t.Fatal("verification modified timeline")
	}

	// Reject stale timeline references.
	fields["expected_version"] = strings.Repeat("0", 64)

	requireUpdateStatus(
		t,
		timelineHTTP(
			f, "POST", verifyPath,
			marshalUpdateRequest(t, fields),
		),
		409,
	)

	fields["expected_version"] = added.VersionToken

	// Reject client-supplied filesystem paths.
	fields["path"] = `C:\outside.txt`

	requireUpdateStatus(
		t,
		timelineHTTP(
			f, "POST", verifyPath,
			marshalUpdateRequest(t, fields),
		),
		400,
	)

	delete(fields, "path")

	// Reject unknown attachment identifiers.
	missingPath := path +
		"/events/" + event.ID +
		"/attachments/" +
		"12345678-1234-4234-8234-123456789abc" +
		"/verify"

	requireUpdateStatus(
		t,
		timelineHTTP(
			f, "POST", missingPath,
			marshalUpdateRequest(t, fields),
		),
		404,
	)
}
