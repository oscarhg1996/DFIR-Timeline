package hunt

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func testHunt(t *testing.T) Hunt {
	t.Helper()

	record, err := New(CreateInput{
		Title:        "Test Threat Hunt",
		CaseNumber:   "HUNT-001",
		Objective:    "Investigate reported indicators",
		Investigator: "Test Analyst",
	})

	if err != nil {
		t.Fatal(err)
	}

	return record
}

func TestNewHunt(t *testing.T) {
	record := testHunt(t)

	if record.Revision != 1 ||
		record.StatusForTest() != StatusOpen ||
		record.CreatedAt.Location() != time.UTC {
		t.Fatal("unexpected hunt defaults")
	}
}

func (h Hunt) StatusForTest() Status {
	return h.Metadata.Status
}

func TestUniqueHuntIdentifiers(t *testing.T) {
	first := testHunt(t)
	second := testHunt(t)

	if first.ID == second.ID {
		t.Fatal("duplicate hunt identifiers")
	}
}

func TestEmptyTitleRejected(t *testing.T) {
	_, err := New(CreateInput{Title: " "})

	if err == nil {
		t.Fatal("expected invalid title error")
	}
}

func TestHuntRoundTrip(t *testing.T) {
	original := testHunt(t)

	original.Intelligence.Summary = "Example campaign"

	original.Intelligence.IOCs = []Indicator{
		{
			ID:    "IOC-001",
			Type:  "domain",
			Value: "malicious.example",
		},
	}

	encoded, err := Encode(original)

	if err != nil {
		t.Fatal(err)
	}

	decoded, err := Decode(bytes.NewReader(encoded))

	if err != nil {
		t.Fatal(err)
	}

	if decoded.ID != original.ID ||
		len(decoded.Intelligence.IOCs) != 1 ||
		decoded.Intelligence.IOCs[0].Value != "malicious.example" {
		t.Fatal("hunt data did not survive round trip")
	}
}

func TestDuplicateJSONPropertiesRejected(t *testing.T) {
	_, err := Decode(strings.NewReader(
		`{"schema_version":1,"schema_version":2}`,
	))

	if err == nil {
		t.Fatal("duplicate JSON properties accepted")
	}
}

func TestUnknownJSONPropertiesRejected(t *testing.T) {
	record := testHunt(t)

	encoded, err := Encode(record)

	if err != nil {
		t.Fatal(err)
	}

	modified := strings.Replace(
		string(encoded),
		"{",
		`{"unexpected_property":true,`,
		1,
	)

	if _, err := Decode(strings.NewReader(modified)); err == nil {
		t.Fatal("unknown JSON property accepted")
	}
}

func TestUnknownSourceRejected(t *testing.T) {
	record := testHunt(t)

	record.Intelligence.IOCs = []Indicator{
		{
			ID:        "IOC-001",
			Type:      "domain",
			Value:     "malicious.example",
			SourceIDs: []string{"MISSING-SOURCE"},
		},
	}

	if err := record.Validate(); err == nil {
		t.Fatal("unknown source accepted")
	}
}

func TestManualIndicatorAccepted(t *testing.T) {
	record := testHunt(t)

	record.Intelligence.IOCs = []Indicator{
		{
			ID:    "IOC-001",
			Type:  "domain",
			Value: "manual.example",
		},
	}

	if err := record.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestCustomActivityCategoryAccepted(t *testing.T) {
	record := testHunt(t)

	id, err := generateID()

	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()

	record.Activities = []Activity{
		{
			ID:          id,
			Title:       "Custom telemetry review",
			Category:    "Custom application logs",
			Status:      ActivityCompleted,
			Disposition: DispositionNoMatches,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}

	if err := record.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestUnsafeSourceURLRejected(t *testing.T) {
	record := testHunt(t)

	record.Intelligence.Sources = []Source{
		{
			ID:    "SRC-001",
			Title: "Invalid source",
			URL:   "javascript:alert(1)",
		},
	}

	if err := record.Validate(); err == nil {
		t.Fatal("unsafe source URL accepted")
	}
}

func TestInvalidSearchPeriodRejected(t *testing.T) {
	id, err := generateID()

	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	earlier := now.Add(-time.Hour)

	activity := Activity{
		ID:          id,
		Title:       "Network review",
		Category:    "Network",
		Status:      ActivityPending,
		Disposition: DispositionNotAssessed,
		SearchStart: &now,
		SearchEnd:   &earlier,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := activity.Validate(); err == nil {
		t.Fatal("invalid search period accepted")
	}
}
