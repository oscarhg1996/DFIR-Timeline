package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/tagbank"
)

func TestTagBankAPI(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	directory := t.TempDir()

	bank, err := tagbank.NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	f.app.httpServer = newWorkspaceSessionServer(
		incidentTestHost,
		f.app.sessions,
		f.profileStore,
		f.store,
		true,
		&storageSettings{tags: bank},
	)

	response := timelineHTTP(f, "GET", "/api/tags", "")
	requireUpdateStatus(t, response, http.StatusOK)

	var list tagListResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &list,
	); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(list.Tags, "Phishing") {
		t.Fatal("default tags missing")
	}

	response = timelineHTTP(
		f, "POST", "/api/tags",
		`{"name":"Synthetic Custom Tag"}`,
	)

	requireUpdateStatus(t, response, http.StatusCreated)

	var created tagCreateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &created,
	); err != nil {
		t.Fatal(err)
	}

	if !created.Created ||
		created.Name != "Synthetic Custom Tag" {
		t.Fatal("custom tag creation failed")
	}

	response = timelineHTTP(
		f, "POST", "/api/tags",
		`{"name":"synthetic custom tag"}`,
	)

	requireUpdateStatus(t, response, http.StatusOK)

	if err := json.Unmarshal(
		response.Body.Bytes(), &created,
	); err != nil {
		t.Fatal(err)
	}

	if created.Created ||
		created.Name != "Synthetic Custom Tag" {
		t.Fatal("duplicate protection failed")
	}

	reopened, err := tagbank.NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	values, err := reopened.List()

	if err != nil ||
		!slices.Contains(values, "Synthetic Custom Tag") {
		t.Fatal("API-created tag did not persist")
	}

	response = timelineHTTP(f, "GET", "/api/tags", "")
	requireUpdateStatus(t, response, http.StatusOK)

	if err := json.Unmarshal(
		response.Body.Bytes(), &list,
	); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(list.Tags, "Synthetic Custom Tag") {
		t.Fatal("custom tag missing from API")
	}

	response = timelineHTTP(
		f, "POST", "/api/tags",
		`{"name":" Invalid Tag"}`,
	)

	requireUpdateStatus(t, response, http.StatusBadRequest)

	response = timelineHTTPRequest(
		f, "GET", "/api/tags", "",
		"", "http://"+incidentTestHost,
	)

	requireUpdateStatus(t, response, http.StatusUnauthorized)

	response = timelineHTTPRequest(
		f, "POST", "/api/tags",
		`{"name":"Unauthorized Tag"}`,
		"", "http://"+incidentTestHost,
	)

	requireUpdateStatus(t, response, http.StatusUnauthorized)

	response = timelineHTTPRequest(
		f, "POST", "/api/tags",
		`{"name":"Foreign Origin Tag"}`,
		f.token, "https://example.invalid",
	)

	requireUpdateStatus(t, response, http.StatusForbidden)

	values, err = reopened.List()

	if err != nil ||
		len(values) != len(tagbank.Defaults())+1 {
		t.Fatal("rejected requests modified tag bank")
	}
}

func TestTagTimelineAPI(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	path := "/api/incidents/" + f.record.ID

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	fields := timelineInput(current)

	fields["tags"] = []string{
		"Phishing", "Synthetic Tag",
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
		!slices.Equal(added.Events[0].Tags, []string{
			"Phishing", "Synthetic Tag",
		}) {
		t.Fatal("event tags not persisted")
	}

	event := added.Events[0]
	eventPath := path + "/events/" + event.ID

	fields = timelineInput(added)
	fields["event_revision"] = strconv.FormatUint(
		event.Revision, 10,
	)

	fields["tags"] = []string{"Phishing", "phishing"}

	response := timelineHTTP(
		f, "PUT", eventPath,
		marshalUpdateRequest(t, fields),
	)

	requireUpdateStatus(t, response, http.StatusBadRequest)

	// Omitted tags preserve current assignments.
	delete(fields, "tags")
	fields["title"] = "Updated synthetic event"

	edited := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		),
		http.StatusOK,
	)

	if !slices.Equal(
		edited.Events[0].Tags,
		event.Tags,
	) {
		t.Fatal("ordinary edit removed tags")
	}

	// An explicit empty array removes assignments.
	fields = timelineInput(edited)
	fields["event_revision"] = strconv.FormatUint(
		edited.Events[0].Revision, 10,
	)
	fields["tags"] = []string{}

	cleared := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		),
		http.StatusOK,
	)

	if len(cleared.Events[0].Tags) != 0 ||
		cleared.AuditCount != added.AuditCount+2 {
		t.Fatal("tag removal or audit update failed")
	}

	reloaded := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if len(reloaded.Events[0].Tags) != 0 ||
		reloaded.VersionToken != cleared.VersionToken {
		t.Fatal("tag changes not retained on reload")
	}
}
