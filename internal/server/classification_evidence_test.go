package server

import (
	"net/http"
	"strconv"
	"testing"
)

func TestClassificationEvidenceAPI(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	fields := timelineInput(initial)

	fields["tags"] = []string{
		"Phishing", "Synthetic Evidence",
	}

	fields["attack_technique_ids"] = []string{
		"T1566", "T1059.001",
	}

	// Invalid classification must not create an event.
	fields["attack_technique_ids"] = []string{"T0000"}

	requireUpdateStatus(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			fields,
			[]syntheticUpload{
				{"Rejected.txt", "Synthetic evidence"},
			},
		),
		http.StatusBadRequest,
	)

	unchanged := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if unchanged.VersionToken != initial.VersionToken ||
		unchanged.AuditCount != initial.AuditCount {
		t.Fatal("rejected classification modified timeline")
	}

	fields["attack_technique_ids"] = []string{
		"T1566", "T1059.001",
	}

	added := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "POST", path+"/events",
			fields,
			[]syntheticUpload{
				{"Evidence.txt", "Synthetic evidence"},
			},
		),
		http.StatusCreated,
	)

	if len(added.Events) != 1 {
		t.Fatal("classified event missing")
	}

	event := added.Events[0]

	if len(event.Tags) != 2 ||
		len(event.AttackTechniques) != 2 ||
		len(event.Attachments) != 1 {
		t.Fatal("combined event fields not persisted")
	}

	if event.AttackTechniques[0].ID != "T1566" ||
		event.AttackTechniques[1].Name != "PowerShell" ||
		event.Attachments[0].OriginalName != "Evidence.txt" {
		t.Fatal("combined event metadata incorrect")
	}

	fields = timelineInput(added)

	fields["event_revision"] = strconv.FormatUint(
		event.Revision, 10,
	)

	fields["retained_attachment_ids"] = []string{
		event.Attachments[0].ID,
	}

	fields["attack_technique_ids"] = []string{}

	edited := decodeTimelineResponse(
		t,
		evidenceHTTP(
			t, f, "PUT",
			path+"/events/"+event.ID,
			fields,
			[]syntheticUpload{
				{"Additional.csv", "Synthetic CSV"},
			},
		),
		http.StatusOK,
	)

	if len(edited.Events[0].Tags) != 2 ||
		len(edited.Events[0].AttackTechniques) != 0 ||
		len(edited.Events[0].Attachments) != 2 ||
		edited.AuditCount != added.AuditCount+1 {
		t.Fatal("combined event edit failed")
	}

	reloaded := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if reloaded.VersionToken != edited.VersionToken {
		t.Fatal("combined event changes did not persist")
	}

	requireOriginalRecord(t, f)
}
