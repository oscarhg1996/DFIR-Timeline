package server

import (
	"net/http"
	"strconv"
	"testing"
)

func TestReferenceAPIEventLifecycle(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	fields := timelineInput(initial)

	fields["references"] = []map[string]string{
		{
			"label": "Synthetic investigation",
			"url":   "https://example.com/incidents/1",
		},
		{
			"url": "https://example.com/evidence/2",
		},
	}

	added := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "POST", path+"/events",
			marshalUpdateRequest(t, fields),
		),
		http.StatusCreated,
	)

	if len(added.Events) != 1 ||
		len(added.Events[0].References) != 2 ||
		added.AuditCount != 1 {
		t.Fatal("references not persisted")
	}

	event := added.Events[0]
	eventPath := path + "/events/" + event.ID

	if event.References[0].Label != "Synthetic investigation" {
		t.Fatal("reference label not preserved")
	}

	// An ordinary event edit must preserve references.
	fields = timelineInput(added)

	fields["event_revision"] = strconv.FormatUint(
		event.Revision, 10,
	)

	fields["description"] = "Updated description"

	edited := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		),
		http.StatusOK,
	)

	if len(edited.Events[0].References) != 2 ||
		edited.AuditCount != 2 {
		t.Fatal("ordinary edit lost references")
	}

	// Replace the existing URL references.
	fields = timelineInput(edited)

	fields["event_revision"] = strconv.FormatUint(
		edited.Events[0].Revision, 10,
	)

	fields["references"] = []map[string]string{
		{
			"label": "Updated reference",
			"url":   "https://example.com/updated",
		},
	}

	replaced := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		),
		http.StatusOK,
	)

	if len(replaced.Events[0].References) != 1 ||
		replaced.Events[0].References[0].Label !=
			"Updated reference" ||
		replaced.AuditCount != 3 {
		t.Fatal("reference edit failed")
	}

	// An explicit empty list removes references.
	fields = timelineInput(replaced)

	fields["event_revision"] = strconv.FormatUint(
		replaced.Events[0].Revision, 10,
	)

	fields["references"] = []map[string]string{}

	removed := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		),
		http.StatusOK,
	)

	if len(removed.Events[0].References) != 0 ||
		removed.AuditCount != 4 {
		t.Fatal("reference removal failed")
	}

	reloaded := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if reloaded.VersionToken != removed.VersionToken {
		t.Fatal("reference changes did not persist")
	}
}

func TestReferenceAPIRejectsUnsafeURLs(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	for _, value := range []string{
		"javascript:alert(1)",
		"file:///C:/Windows",
		"data:text/html,test",
		"https://user:password@example.com",
		"//example.com",
	} {
		fields := timelineInput(initial)

		fields["references"] = []map[string]string{
			{"url": value},
		}

		requireUpdateStatus(
			t,
			timelineHTTP(
				f, "POST", path+"/events",
				marshalUpdateRequest(t, fields),
			),
			http.StatusBadRequest,
		)
	}

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if current.VersionToken != initial.VersionToken {
		t.Fatal("invalid reference modified timeline")
	}
}

func TestReferenceAPIWithFileAttachments(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	fields := timelineInput(initial)

	fields["references"] = []map[string]string{
		{
			"label": "Synthetic investigation",
			"url":   "https://example.com/incidents/1",
		},
	}

	added := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			fields,
			[]syntheticUpload{
				{"Email.txt", "Synthetic evidence"},
			},
		),
		http.StatusCreated,
	)

	if len(added.Events) != 1 ||
		len(added.Events[0].Attachments) != 1 ||
		len(added.Events[0].References) != 1 {
		t.Fatal("combined evidence submission failed")
	}

	event := added.Events[0]

	fields = timelineInput(added)

	fields["event_revision"] = strconv.FormatUint(
		event.Revision, 10,
	)

	fields["references"] = []map[string]string{}

	edited := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "PUT", path+"/events/"+event.ID,
			marshalUpdateRequest(t, fields),
		),
		http.StatusOK,
	)

	if len(edited.Events[0].Attachments) != 1 ||
		edited.Events[0].Attachments[0].ID !=
			event.Attachments[0].ID ||
		len(edited.Events[0].References) != 0 {
		t.Fatal("URL removal affected stored files")
	}
}
