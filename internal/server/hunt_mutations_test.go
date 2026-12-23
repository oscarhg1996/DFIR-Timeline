package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
)

func decodeTestHunt(
	t *testing.T,
	response *httptest.ResponseRecorder,
	expectedStatus int,
) hunt.Hunt {
	t.Helper()

	if response.Code != expectedStatus {
		t.Fatalf(
			"expected status %d, got %d: %s",
			expectedStatus,
			response.Code,
			response.Body.String(),
		)
	}

	var record hunt.Hunt

	if err := json.Unmarshal(
		response.Body.Bytes(), &record,
	); err != nil {
		t.Fatal(err)
	}

	return record
}

func createMutationTestHunt(
	t *testing.T,
	f huntAPIFixture,
) hunt.Hunt {
	t.Helper()

	return decodeTestHunt(
		t,
		f.valid(
			http.MethodPost,
			"/api/hunts",
			`{"title":"Synthetic threat hunt"}`,
		),
		http.StatusCreated,
	)
}

func mutationBody(
	t *testing.T,
	revision uint64,
	name string,
	payload any,
) string {
	t.Helper()

	data, err := json.Marshal(map[string]any{
		"revision": revision,
		name:       payload,
	})

	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func TestHuntMutationCompleteWorkflow(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	record := createMutationTestHunt(t, f)
	base := "/api/hunts/" + record.ID

	imported := hunt.IntelligenceImport{
		SchemaVersion: 1,
		Intelligence: hunt.Intelligence{
			Summary: "Synthetic phishing campaign",
			IOCs: []hunt.Indicator{
				{
					ID:    "IOC-001",
					Type:  "domain",
					Value: "malicious.example",
				},
			},
		},
	}

	record = decodeTestHunt(
		t,
		f.valid(
			http.MethodPost,
			base+"/intelligence/import",
			mutationBody(
				t, record.Revision,
				"import", imported,
			),
		),
		http.StatusOK,
	)

	metadata := huntMetadataInput{
		Title:      "Updated threat hunt",
		CaseNumber: "HUNT-001",
		Objective:  "Investigate reported infrastructure",
		Scope:      "Endpoint and perimeter telemetry",
		Status:     hunt.StatusInProgress,
	}

	record = decodeTestHunt(
		t,
		f.valid(
			http.MethodPut,
			base+"/metadata",
			mutationBody(
				t, record.Revision,
				"metadata", metadata,
			),
		),
		http.StatusOK,
	)

	if record.Metadata.Investigator != "Jane Doe" {
		t.Fatal("investigator was unexpectedly modified")
	}

	activity := hunt.ActivityInput{
		Title:         "Review reported domains",
		Category:      "Network",
		Platform:      "Microsoft Defender XDR",
		QueryLanguage: "KQL",
		Query:         "DeviceNetworkEvents",
	}

	record = decodeTestHunt(
		t,
		f.valid(
			http.MethodPost,
			base+"/activities",
			mutationBody(
				t, record.Revision,
				"activity", activity,
			),
		),
		http.StatusCreated,
	)

	if len(record.Activities) != 1 {
		t.Fatal("activity was not created")
	}

	activityID := record.Activities[0].ID

	var count uint64 = 0

	activity.ResultCount = &count
	activity.Status = hunt.ActivityCompleted
	activity.Disposition = hunt.DispositionNoMatches
	activity.Findings = "No matching network events."

	record = decodeTestHunt(
		t,
		f.valid(
			http.MethodPut,
			base+"/activities/"+activityID,
			mutationBody(
				t, record.Revision,
				"activity", activity,
			),
		),
		http.StatusOK,
	)

	intelligence := record.Intelligence
	intelligence.Summary = "Reviewed phishing intelligence"

	record = decodeTestHunt(
		t,
		f.valid(
			http.MethodPut,
			base+"/intelligence",
			mutationBody(
				t, record.Revision,
				"intelligence", intelligence,
			),
		),
		http.StatusOK,
	)

	assessment := hunt.Assessment{
		ExecutiveSummary: "Initial hunt completed",
		Conclusion:       "No matches in reviewed network data.",
		Limitations:      "Limited to available endpoint telemetry.",
		Recommendations:  "Continue monitoring.",
	}

	record = decodeTestHunt(
		t,
		f.valid(
			http.MethodPut,
			base+"/assessment",
			mutationBody(
				t, record.Revision,
				"assessment", assessment,
			),
		),
		http.StatusOK,
	)

	saved := decodeTestHunt(
		t,
		f.valid(http.MethodGet, base, ""),
		http.StatusOK,
	)

	if saved.Revision != 7 ||
		saved.Metadata.Title != "Updated threat hunt" ||
		saved.Assessment != assessment ||
		len(saved.Intelligence.IOCs) != 1 ||
		len(saved.Activities) != 1 {
		t.Fatal("unexpected persisted hunt contents")
	}

	result := saved.Activities[0]

	if result.ID != activityID ||
		result.ResultCount == nil ||
		*result.ResultCount != 0 ||
		result.Disposition != hunt.DispositionNoMatches {
		t.Fatal("activity findings were not preserved")
	}

	if !reflect.DeepEqual(saved, record) {
		t.Fatal("retrieved hunt differs from saved hunt")
	}
}

func TestHuntMutationRejectsStaleRevision(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)
	record := createMutationTestHunt(t, f)

	path := "/api/hunts/" + record.ID + "/assessment"

	body := mutationBody(
		t, record.Revision,
		"assessment",
		hunt.Assessment{Conclusion: "Initial review"},
	)

	response := f.valid(http.MethodPut, path, body)

	if response.Code != http.StatusOK {
		t.Fatal(response.Body.String())
	}

	response = f.valid(http.MethodPut, path, body)

	if response.Code != http.StatusConflict {
		t.Fatal("stale mutation accepted")
	}
}

func TestHuntMutationProtectsInvestigator(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)
	record := createMutationTestHunt(t, f)

	body := fmt.Sprintf(
		`{"revision":%d,"metadata":{
            "title":"Test",
            "status":"open",
            "investigator":"Other Analyst"
        }}`,
		record.Revision,
	)

	response := f.valid(
		http.MethodPut,
		"/api/hunts/"+record.ID+"/metadata",
		body,
	)

	if response.Code != http.StatusBadRequest {
		t.Fatal("protected investigator field accepted")
	}
}

func TestHuntMutationSecurity(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)
	record := createMutationTestHunt(t, f)

	base := "/api/hunts/" + record.ID

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodPut, base + "/metadata"},
		{http.MethodPost, base + "/intelligence/import"},
		{http.MethodPut, base + "/intelligence"},
		{http.MethodPost, base + "/activities"},
		{http.MethodPut, base + "/activities/invalid"},
		{http.MethodPut, base + "/assessment"},
	}

	for _, route := range routes {
		response := f.request(
			route.method, route.path, "{}",
			"", "http://"+huntTestHost,
			"application/json",
		)

		if response.Code != http.StatusUnauthorized {
			t.Fatalf(
				"unauthenticated mutation accepted: %s",
				route.path,
			)
		}

		response = f.request(
			route.method, route.path, "{}",
			f.token, "",
			"application/json",
		)

		if response.Code != http.StatusForbidden {
			t.Fatalf(
				"missing origin accepted: %s",
				route.path,
			)
		}
	}
}

func TestHuntMutationRejectsInvalidJSON(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)
	record := createMutationTestHunt(t, f)

	path := "/api/hunts/" + record.ID + "/assessment"

	for _, body := range []string{
		`null`,
		`[]`,
		`{}`,
		`{"revision":0,"assessment":{}}`,
		`{"revision":1,"assessment":null}`,
		`{"revision":1,"assessment":[]}`,
		`{"revision":1,"revision":2,"assessment":{}}`,
		`{"revision":1,"assessment":{},"unknown":true}`,
		`{"revision":1,"assessment":{"unknown":true}}`,
		`{"revision":1,"assessment":{}} {}`,
	} {
		response := f.valid(
			http.MethodPut, path, body,
		)

		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid mutation accepted: %s", body)
		}
	}

	saved, err := f.store.Get(record.ID)

	if err != nil || saved.Revision != 1 {
		t.Fatal("invalid mutation modified stored hunt")
	}
}

func TestHuntMutationSizeLimit(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)
	record := createMutationTestHunt(t, f)

	response := f.valid(
		http.MethodPut,
		"/api/hunts/"+record.ID+"/assessment",
		strings.Repeat(" ", maxHuntMutationSize+1),
	)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatal("oversized mutation accepted")
	}
}

func TestHuntMutationRejectsImportOverwrite(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)
	record := createMutationTestHunt(t, f)

	path := "/api/hunts/" + record.ID + "/intelligence/import"

	imported := hunt.IntelligenceImport{
		SchemaVersion: 1,
		Intelligence: hunt.Intelligence{
			Summary: "First intelligence import",
		},
	}

	record = decodeTestHunt(
		t,
		f.valid(
			http.MethodPost,
			path,
			mutationBody(
				t, record.Revision,
				"import", imported,
			),
		),
		http.StatusOK,
	)

	imported.Intelligence.Summary = "Replacement intelligence"

	response := f.valid(
		http.MethodPost,
		path,
		mutationBody(
			t, record.Revision,
			"import", imported,
		),
	)

	if response.Code != http.StatusConflict {
		t.Fatal("existing intelligence was overwritten")
	}

	saved, err := f.store.Get(record.ID)

	if err != nil ||
		saved.Intelligence.Summary != "First intelligence import" ||
		saved.Revision != record.Revision {
		t.Fatal("rejected import modified stored intelligence")
	}
}

func TestHuntMutationRejectsInvalidActivity(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)
	record := createMutationTestHunt(t, f)

	response := f.valid(
		http.MethodPost,
		"/api/hunts/"+record.ID+"/activities",
		mutationBody(
			t, record.Revision,
			"activity",
			hunt.ActivityInput{
				Category: "Network",
				Status:   "invalid",
			},
		),
	)

	if response.Code != http.StatusBadRequest {
		t.Fatal("invalid hunting activity accepted")
	}

	saved, err := f.store.Get(record.ID)

	if err != nil ||
		saved.Revision != 1 ||
		len(saved.Activities) != 0 {
		t.Fatal("invalid activity modified hunt")
	}
}
