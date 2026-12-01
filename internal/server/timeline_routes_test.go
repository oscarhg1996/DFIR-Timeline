package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

func timelineHTTPRequest(
	f incidentCreationFixture,
	method string,
	path string,
	body string,
	token string,
	origin string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method,
		"http://"+incidentTestHost+path,
		strings.NewReader(body),
	)

	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	if origin != "" {
		request.Header.Set("Origin", origin)
	}

	request.Header.Set("Content-Type", "application/json")

	response := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(response, request)

	return response
}

func timelineHTTP(
	f incidentCreationFixture,
	method string,
	path string,
	body string,
) *httptest.ResponseRecorder {
	return timelineHTTPRequest(
		f, method, path, body,
		f.token, "http://"+incidentTestHost,
	)
}

func decodeTimelineResponse(
	t *testing.T,
	response *httptest.ResponseRecorder,
	status int,
) timelineResponse {
	t.Helper()

	requireUpdateStatus(t, response, status)

	var result timelineResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	return result
}

func timelineInput(
	current timelineResponse,
) map[string]any {
	return map[string]any{
		"expected_revision":        current.RevisionExact,
		"expected_version":         current.VersionToken,
		"date":                     "2026-11-30",
		"time":                     "05:15:00.123",
		"timezone":                 "America/New_York",
		"title":                    "Synthetic authentication",
		"description":              "Synthetic investigation event",
		"evidence_source":          "Synthetic logs",
		"hidden_from_presentation": false,
	}
}

func TestTimelineAPIEventLifecycle(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if current.RevisionExact != "0" ||
		current.AuditCount != 0 ||
		len(current.Events) != 0 {
		t.Fatal("invalid initial timeline")
	}

	fields := timelineInput(current)

	added := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "POST", path+"/events",
			marshalUpdateRequest(t, fields),
		),
		http.StatusCreated,
	)

	if len(added.Events) != 1 ||
		added.RevisionExact != "1" ||
		added.AuditCount != 1 {
		t.Fatal("event creation not persisted")
	}

	event := added.Events[0]

	if event.CreatedBy.FirstName != "Jane" ||
		event.CreatedBy.LastName != "Doe" ||
		event.Timestamp.UTC.Format("2006-01-02T15:04:05.999999999Z") !=
			"2026-11-30T10:15:00.123Z" {
		t.Fatal("incorrect timestamp or investigator attribution")
	}

	fields = timelineInput(added)
	fields["event_revision"] = "1"
	fields["description"] = "Corrected description"
	fields["hidden_from_presentation"] = true

	eventPath := path + "/events/" + event.ID

	edited := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		),
		http.StatusOK,
	)

	if len(edited.Events) != 1 ||
		edited.Events[0].ID != event.ID ||
		edited.Events[0].Revision != 2 ||
		edited.Events[0].Timestamp != event.Timestamp ||
		!edited.Events[0].HiddenFromPresentation ||
		edited.AuditCount != 2 {
		t.Fatal("incorrect event modification")
	}

	deletion := map[string]any{
		"expected_revision": edited.RevisionExact,
		"expected_version":  edited.VersionToken,
		"event_revision":    "2",
		"confirm_delete":    true,
	}

	deleted := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "DELETE", eventPath,
			marshalUpdateRequest(t, deletion),
		),
		http.StatusOK,
	)

	if len(deleted.Events) != 0 ||
		deleted.AuditCount != 3 ||
		deleted.RevisionExact != "3" {
		t.Fatal("incorrect event deletion")
	}

	auditPath := path + "/timeline/audit?version=" +
		deleted.VersionToken

	response := timelineHTTP(f, "GET", auditPath, "")

	requireUpdateStatus(t, response, http.StatusOK)

	var audit timelineAuditResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &audit,
	); err != nil {
		t.Fatal(err)
	}

	if len(audit.Entries) != 3 ||
		audit.Entries[0].Action != timeline.AuditDeleted ||
		audit.Entries[1].Action != timeline.AuditUpdated ||
		audit.Entries[2].Action != timeline.AuditCreated ||
		audit.Entries[0].Before == nil ||
		audit.Entries[0].Before.ID != event.ID ||
		audit.NextBefore != 0 {
		t.Fatal("incorrect audit history")
	}

	persisted := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if persisted.VersionToken != deleted.VersionToken {
		t.Fatal("audit access modified timeline")
	}

	requireOriginalRecord(t, f)
}

func TestTimelineAPIRejectsInvalidRequests(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	fields := timelineInput(initial)
	body := marshalUpdateRequest(t, fields)
	origin := "http://" + incidentTestHost

	cases := []struct {
		name   string
		body   string
		token  string
		origin string
		status int
	}{
		{"missing token", body, "", origin, 401},
		{"invalid token", body, "invalid", origin, 401},
		{"missing origin", body, f.token, "", 403},
		{"foreign origin", body, f.token, "https://example.invalid", 403},
		{"malformed JSON", "{", f.token, origin, 400},
		{"trailing JSON", body + "{}", f.token, origin, 400},
		{"oversized request", strings.Repeat(" ", 300000), f.token, origin, 413},
		{"null request", "null", f.token, origin, 400},
		{"unknown field", `{"command":"test"}`, f.token, origin, 400},
		{"duplicate field", `{"title":"a","title":"b"}`, f.token, origin, 400},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := timelineHTTPRequest(
				f, "POST", path+"/events",
				tc.body, tc.token, tc.origin,
			)

			requireUpdateStatus(t, response, tc.status)
		})
	}

	invalidFields := []struct {
		name  string
		key   string
		value any
	}{
		{"missing title", "title", ""},
		{"invalid date", "date", "2026-02-30"},
		{"invalid time", "time", "25:00"},
		{"invalid timezone", "timezone", "Invalid/Zone"},
		{"invalid offset", "utc_offset", "+15:00"},
		{"null title", "title", nil},
		{"invalid revision", "expected_revision", "00"},
		{"invalid hash", "expected_version", "bad"},
		{"spoofed investigator", "created_by", "Spoofed"},
		{"spoofed event ID", "event_id", "arbitrary"},
	}

	for _, tc := range invalidFields {
		t.Run(tc.name, func(t *testing.T) {
			candidate := timelineInput(initial)
			candidate[tc.key] = tc.value

			response := timelineHTTP(
				f, "POST", path+"/events",
				marshalUpdateRequest(t, candidate),
			)

			requireUpdateStatus(t, response, 400)
		})
	}

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if current.VersionToken != initial.VersionToken {
		t.Fatal("rejected requests modified timeline")
	}
}

func TestTimelineAPIConflictsAndAuditProtection(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID
	origin := "http://" + incidentTestHost

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	body := marshalUpdateRequest(
		t, timelineInput(initial),
	)

	added := decodeTimelineResponse(
		t,
		timelineHTTP(f, "POST", path+"/events", body),
		http.StatusCreated,
	)

	requireUpdateStatus(
		t,
		timelineHTTP(f, "POST", path+"/events", body),
		http.StatusConflict,
	)

	event := added.Events[0]
	eventPath := path + "/events/" + event.ID

	deletion := map[string]any{
		"expected_revision": added.RevisionExact,
		"expected_version":  added.VersionToken,
		"event_revision":    strconv.FormatUint(event.Revision, 10),
		"confirm_delete":    false,
	}

	requireUpdateStatus(
		t,
		timelineHTTP(
			f, "DELETE", eventPath,
			marshalUpdateRequest(t, deletion),
		),
		http.StatusBadRequest,
	)

	deletion["confirm_delete"] = true
	deletion["event_revision"] = "99"

	requireUpdateStatus(
		t,
		timelineHTTP(
			f, "DELETE", eventPath,
			marshalUpdateRequest(t, deletion),
		),
		http.StatusConflict,
	)

	auditPath := path + "/timeline/audit?version=" +
		added.VersionToken

	requireUpdateStatus(
		t,
		timelineHTTPRequest(
			f, "GET", auditPath, "", "", origin,
		),
		http.StatusUnauthorized,
	)

	requireUpdateStatus(
		t,
		timelineHTTP(f, "DELETE", auditPath, "{}"),
		http.StatusMethodNotAllowed,
	)

	requireUpdateStatus(
		t,
		timelineHTTP(
			f, "GET",
			path+"/timeline/audit?version="+initial.VersionToken,
			"",
		),
		http.StatusConflict,
	)

	for _, suffix := range []string{
		"&before=0",
		"&before=-1",
		"&before=99999",
		"&before=1&before=2",
		"&unexpected=true",
	} {
		requireUpdateStatus(
			t,
			timelineHTTP(f, "GET", auditPath+suffix, ""),
			http.StatusBadRequest,
		)
	}

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if current.VersionToken != added.VersionToken {
		t.Fatal("rejected operations modified timeline")
	}
}
