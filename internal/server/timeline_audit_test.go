package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"
)

func TestTimelineAuditPagination(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	for i := 1; i <= 103; i++ {
		fields := timelineInput(current)
		fields["title"] = fmt.Sprintf("Synthetic event %d", i)

		current = decodeTimelineResponse(
			t,
			timelineHTTP(
				f, "POST", path+"/events",
				marshalUpdateRequest(t, fields),
			),
			http.StatusCreated,
		)
	}

	auditPath := path + "/timeline/audit?version=" +
		current.VersionToken

	expectedSequence := uint64(103)
	cursor := uint64(0)

	seen := make(map[uint64]bool)

	for page, expectedCount := range []int{50, 50, 3} {
		requestPath := auditPath

		if cursor != 0 {
			requestPath += "&before=" +
				strconv.FormatUint(cursor, 10)
		}

		response := timelineHTTP(
			f, "GET", requestPath, "",
		)

		requireUpdateStatus(t, response, http.StatusOK)

		var result timelineAuditResponse

		if err := json.Unmarshal(
			response.Body.Bytes(), &result,
		); err != nil {
			t.Fatal(err)
		}

		if result.VersionToken != current.VersionToken ||
			result.RevisionExact != "103" ||
			result.IncidentID != f.record.ID ||
			len(result.Entries) != expectedCount {
			t.Fatalf("incorrect audit page %d", page+1)
		}

		for _, entry := range result.Entries {
			if entry.Sequence != expectedSequence ||
				seen[entry.Sequence] {
				t.Fatal("duplicate or missing audit sequence")
			}

			seen[entry.Sequence] = true
			expectedSequence--
		}

		cursor = result.NextBefore

		expectedCursor := []uint64{54, 4, 0}[page]

		if cursor != expectedCursor {
			t.Fatalf(
				"incorrect cursor: expected %d, received %d",
				expectedCursor, cursor,
			)
		}
	}

	if len(seen) != 103 || expectedSequence != 0 {
		t.Fatal("incomplete audit history")
	}

	// A new event invalidates all cursors tied to the old version.
	fields := timelineInput(current)
	fields["title"] = "New event after pagination"

	updated := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "POST", path+"/events",
			marshalUpdateRequest(t, fields),
		),
		http.StatusCreated,
	)

	if updated.VersionToken == current.VersionToken {
		t.Fatal("timeline version did not change")
	}

	requireUpdateStatus(
		t,
		timelineHTTP(
			f, "GET", auditPath+"&before=54", "",
		),
		http.StatusConflict,
	)
}

func TestTimelineAuditEmptyHistory(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	response := timelineHTTP(
		f, "GET",
		path+"/timeline/audit?version="+current.VersionToken,
		"",
	)

	requireUpdateStatus(t, response, http.StatusOK)

	var result timelineAuditResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Entries == nil ||
		len(result.Entries) != 0 ||
		result.NextBefore != 0 ||
		result.RevisionExact != "0" {
		t.Fatal("invalid empty audit response")
	}
}
