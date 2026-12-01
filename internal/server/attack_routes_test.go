package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/attack"
	"github.com/oscarhg1996/DFIR-Timeline/internal/tagbank"
)

func TestAttackCatalogAPI(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	bank, err := tagbank.NewStore(t.TempDir())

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

	response := timelineHTTP(
		f, "GET", "/api/attack/catalog", "",
	)

	requireUpdateStatus(t, response, http.StatusOK)

	var catalog struct {
		SchemaVersion int    `json:"schema_version"`
		Domain        string `json:"domain"`
		Version       string `json:"version"`
		Techniques    []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"techniques"`
	}

	if err := json.Unmarshal(
		response.Body.Bytes(), &catalog,
	); err != nil {
		t.Fatal(err)
	}

	if catalog.SchemaVersion != 1 ||
		catalog.Domain != "enterprise-attack" ||
		catalog.Version != attack.CatalogVersion ||
		len(catalog.Techniques) != 706 {
		t.Fatal("unexpected catalog metadata")
	}

	found := false

	for _, technique := range catalog.Techniques {
		if technique.ID == "T1059.001" &&
			technique.Name == "PowerShell" {
			found = true
		}
	}

	if !found {
		t.Fatal("PowerShell technique missing")
	}

	for _, token := range []string{"", "invalid-token"} {
		response = timelineHTTPRequest(
			f, "GET", "/api/attack/catalog", "",
			token, "http://"+incidentTestHost,
		)

		requireUpdateStatus(t, response, http.StatusUnauthorized)
	}

	response = timelineHTTPRequest(
		f, "GET", "/api/attack/catalog", "",
		f.token, "https://example.invalid",
	)

	requireUpdateStatus(t, response, http.StatusForbidden)

	response = timelineHTTP(
		f, "POST", "/api/attack/catalog", `{}`,
	)

	requireUpdateStatus(t, response, http.StatusMethodNotAllowed)
}

func TestAttackTimelineAPI(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	path := "/api/incidents/" + f.record.ID

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	fields := timelineInput(current)

	fields["tags"] = []string{"Phishing"}
	fields["attack_technique_ids"] = []string{
		"T1059.001", "T1566",
	}

	added := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "POST", path+"/events",
			marshalUpdateRequest(t, fields),
		),
		http.StatusCreated,
	)

	if len(added.Events) != 1 {
		t.Fatal("event not created")
	}

	event := added.Events[0]

	if len(event.AttackTechniques) != 2 ||
		event.AttackTechniques[0].ID != "T1059.001" ||
		event.AttackTechniques[0].Name != "PowerShell" ||
		event.AttackTechniques[1].ID != "T1566" ||
		event.AttackTechniques[1].Name != "Phishing" {
		t.Fatal("classification resolution failed")
	}

	for _, technique := range event.AttackTechniques {
		if technique.CatalogVersion != attack.CatalogVersion {
			t.Fatal("classification catalog version missing")
		}
	}

	if !slices.Equal(event.Tags, []string{"Phishing"}) {
		t.Fatal("classification interfered with tagging")
	}

	eventPath := path + "/events/" + event.ID

	fields = timelineInput(added)

	fields["event_revision"] = strconv.FormatUint(
		event.Revision, 10,
	)

	invalid := [][]string{
		{"T0000"},
		{"t1059.001"},
		{"T1059.001", "T1059.001"},
		{""},
		{"PowerShell"},
	}

	for _, identifiers := range invalid {
		fields["attack_technique_ids"] = identifiers

		response := timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		)

		requireUpdateStatus(t, response, http.StatusBadRequest)
	}

	oversized := make([]string, 21)

	for i := range oversized {
		oversized[i] = "T1059.001"
	}

	fields["attack_technique_ids"] = oversized

	requireUpdateStatus(
		t,
		timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		),
		http.StatusBadRequest,
	)

	// Rejected requests must not modify the timeline.
	unchanged := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if unchanged.VersionToken != added.VersionToken ||
		unchanged.AuditCount != added.AuditCount {
		t.Fatal("invalid classifications modified timeline")
	}

	// Ordinary edits must preserve classification snapshots.
	delete(fields, "attack_technique_ids")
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
		edited.Events[0].AttackTechniques,
		event.AttackTechniques,
	) {
		t.Fatal("ordinary edit modified classifications")
	}

	// Replacing classifications must preserve unrelated tags.
	fields = timelineInput(edited)

	fields["event_revision"] = strconv.FormatUint(
		edited.Events[0].Revision, 10,
	)

	fields["attack_technique_ids"] = []string{"T1078"}

	replaced := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		),
		http.StatusOK,
	)

	if len(replaced.Events[0].AttackTechniques) != 1 ||
		replaced.Events[0].AttackTechniques[0].ID != "T1078" ||
		!slices.Equal(replaced.Events[0].Tags, event.Tags) {
		t.Fatal("classification replacement failed")
	}

	// Explicit empty array removes all classifications.
	fields = timelineInput(replaced)

	fields["event_revision"] = strconv.FormatUint(
		replaced.Events[0].Revision, 10,
	)

	fields["attack_technique_ids"] = []string{}

	cleared := decodeTimelineResponse(
		t,
		timelineHTTP(
			f, "PUT", eventPath,
			marshalUpdateRequest(t, fields),
		),
		http.StatusOK,
	)

	if len(cleared.Events[0].AttackTechniques) != 0 ||
		!slices.Equal(cleared.Events[0].Tags, event.Tags) ||
		cleared.AuditCount != added.AuditCount+3 {
		t.Fatal("classification removal or audit count failed")
	}

	reloaded := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if reloaded.VersionToken != cleared.VersionToken ||
		len(reloaded.Events[0].AttackTechniques) != 0 {
		t.Fatal("classification changes did not persist")
	}

	// Confirm previous classifications remain in audit snapshots.
	response := timelineHTTP(
		f, "GET",
		path+"/timeline/audit?version="+reloaded.VersionToken,
		"",
	)

	requireUpdateStatus(t, response, http.StatusOK)

	type snapshot struct {
		Techniques []struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			CatalogVersion string `json:"catalog_version"`
		} `json:"attack_techniques"`
	}

	var audit struct {
		Entries []struct {
			Before *snapshot `json:"before"`
			After  *snapshot `json:"after"`
		} `json:"entries"`
	}

	if err := json.Unmarshal(
		response.Body.Bytes(), &audit,
	); err != nil {
		t.Fatal(err)
	}

	foundOriginal := false
	foundRemoval := false

	for _, entry := range audit.Entries {
		for _, value := range []*snapshot{
			entry.Before, entry.After,
		} {
			if value == nil {
				continue
			}

			for _, technique := range value.Techniques {
				if technique.ID == "T1059.001" &&
					technique.Name == "PowerShell" &&
					technique.CatalogVersion == attack.CatalogVersion {
					foundOriginal = true
				}
			}
		}

		if entry.Before != nil &&
			entry.After != nil &&
			len(entry.Before.Techniques) == 1 &&
			entry.Before.Techniques[0].ID == "T1078" &&
			len(entry.After.Techniques) == 0 {
			foundRemoval = true
		}
	}

	if !foundOriginal || !foundRemoval {
		t.Fatal("classification audit snapshots incomplete")
	}
}
