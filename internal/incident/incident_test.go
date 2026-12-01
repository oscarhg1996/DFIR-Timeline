package incident

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

func testInvestigator() profile.Investigator {
	return profile.Investigator{
		FirstName: "John",
		LastName:  "Doe",
	}
}

func testIncident(t *testing.T) Incident {
	t.Helper()

	record, err := New(
		CreateInput{
			Title:      "Synthetic Security Investigation",
			CaseNumber: "TEST-001",
		},
		testInvestigator(),
	)

	if err != nil {
		t.Fatal(err)
	}

	return record
}

func TestNewIncidentDefaults(t *testing.T) {
	record := testIncident(t)

	if record.SchemaVersion != SchemaVersion {
		t.Error("incorrect schema version")
	}

	if record.Revision != 1 {
		t.Error("incorrect initial revision")
	}

	if record.Metadata.Status != StatusOpen {
		t.Error("incorrect initial status")
	}

	if record.Metadata.Severity != SeverityUnassigned {
		t.Error("incorrect initial severity")
	}

	if record.Metadata.Disposition != DispositionUndetermined {
		t.Error("incorrect initial disposition")
	}

	if record.Settings.DisplayTimezone != "UTC" {
		t.Error("incorrect initial timezone")
	}

	if record.Metadata.Investigator != testInvestigator() {
		t.Error("incorrect investigator snapshot")
	}

	if !record.CreatedAt.Equal(record.UpdatedAt) {
		t.Error("initial timestamps do not match")
	}

	if err := record.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestIncidentIDGeneration(t *testing.T) {
	seen := make(map[string]bool)

	for index := 0; index < 1000; index++ {
		identifier, err := generateIncidentID()

		if err != nil {
			t.Fatal(err)
		}

		if !incidentIDPattern.MatchString(identifier) {
			t.Fatal("invalid generated UUID")
		}

		if seen[identifier] {
			t.Fatal("duplicate generated identifier")
		}

		seen[identifier] = true
	}
}

func TestIncidentUTCNormalization(t *testing.T) {
	local := time.Date(
		2026, 11, 29, 10, 30, 0, 0,
		time.FixedZone("TestOffset", -5*60*60),
	)

	record, err := newIncident(
		CreateInput{Title: "Test"},
		testInvestigator(),
		"79f95db4-6fa0-4dd4-9e42-91ad91f9d840",
		local,
	)

	if err != nil {
		t.Fatal(err)
	}

	expected := time.Date(
		2026, 11, 29, 15, 30, 0, 0,
		time.UTC,
	)

	if !record.CreatedAt.Equal(expected) ||
		record.CreatedAt.Location() != time.UTC {
		t.Error("creation timestamp not normalized to UTC")
	}
}

func TestIncidentInputNormalization(t *testing.T) {
	record, err := New(
		CreateInput{
			Title:           "  Synthetic Incident  ",
			CaseNumber:      "  TEST-001  ",
			Description:     "Line one\nLine two",
			Severity:        SeverityHigh,
			DisplayTimezone: " America/New_York ",
		},
		testInvestigator(),
	)

	if err != nil {
		t.Fatal(err)
	}

	if record.Metadata.Title != "Synthetic Incident" ||
		record.Metadata.CaseNumber != "TEST-001" ||
		record.Metadata.Severity != SeverityHigh ||
		record.Settings.DisplayTimezone != "America/New_York" ||
		record.Metadata.Description != "Line one\nLine two" {
		t.Error("incorrect incident normalization")
	}
}

func TestIncidentInvestigatorSnapshot(t *testing.T) {
	investigator := testInvestigator()

	record, err := New(
		CreateInput{Title: "Test"},
		investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	investigator.FirstName = "Alice"

	if record.Metadata.Investigator.FirstName != "John" {
		t.Error("investigator snapshot was modified")
	}
}

func TestIncidentValidation(t *testing.T) {
	cases := []struct {
		name     string
		modify   func(*Incident)
		expected error
	}{
		{
			"Unsupported schema",
			func(i *Incident) { i.SchemaVersion = 999 },
			ErrInvalidSchema,
		},
		{
			"Invalid identifier",
			func(i *Incident) { i.ID = "../outside" },
			ErrInvalidID,
		},
		{
			"Zero revision",
			func(i *Incident) { i.Revision = 0 },
			ErrInvalidRevision,
		},
		{
			"Missing title",
			func(i *Incident) { i.Metadata.Title = "" },
			ErrInvalidTitle,
		},
		{
			"Whitespace title",
			func(i *Incident) { i.Metadata.Title = "   " },
			ErrInvalidTitle,
		},
		{
			"Oversized title",
			func(i *Incident) {
				i.Metadata.Title = strings.Repeat("x", 251)
			},
			ErrInvalidTitle,
		},
		{
			"Control character in title",
			func(i *Incident) {
				i.Metadata.Title = "Test\x00"
			},
			ErrInvalidTitle,
		},
		{
			"Invalid UTF8 title",
			func(i *Incident) {
				i.Metadata.Title = string([]byte{0xff})
			},
			ErrInvalidTitle,
		},
		{
			"Oversized case number",
			func(i *Incident) {
				i.Metadata.CaseNumber = strings.Repeat("x", 101)
			},
			ErrInvalidCaseNumber,
		},
		{
			"Oversized description",
			func(i *Incident) {
				i.Metadata.Description = strings.Repeat("x", 20001)
			},
			ErrInvalidDescription,
		},
		{
			"Invalid description character",
			func(i *Incident) {
				i.Metadata.Description = "Test\x00"
			},
			ErrInvalidDescription,
		},
		{
			"Invalid severity",
			func(i *Incident) {
				i.Metadata.Severity = "unknown"
			},
			ErrInvalidSeverity,
		},
		{
			"Invalid status",
			func(i *Incident) {
				i.Metadata.Status = "unknown"
			},
			ErrInvalidStatus,
		},
		{
			"Invalid disposition",
			func(i *Incident) {
				i.Metadata.Disposition = "unknown"
			},
			ErrInvalidDisposition,
		},
		{
			"Invalid investigator",
			func(i *Incident) {
				i.Metadata.Investigator.FirstName = ""
			},
			ErrInvalidInvestigator,
		},
		{
			"Invalid timezone",
			func(i *Incident) {
				i.Settings.DisplayTimezone = "Invalid/Timezone"
			},
			ErrInvalidTimezone,
		},
		{
			"Machine dependent timezone",
			func(i *Incident) {
				i.Settings.DisplayTimezone = "Local"
			},
			ErrInvalidTimezone,
		},
		{
			"Timezone path traversal",
			func(i *Incident) {
				i.Settings.DisplayTimezone = "../outside"
			},
			ErrInvalidTimezone,
		},
		{
			"Missing creation timestamp",
			func(i *Incident) {
				i.CreatedAt = time.Time{}
			},
			ErrInvalidTimestamp,
		},
		{
			"Modification precedes creation",
			func(i *Incident) {
				i.UpdatedAt = i.CreatedAt.Add(-time.Second)
			},
			ErrInvalidTimestamp,
		},
		{
			"Non UTC timestamp",
			func(i *Incident) {
				i.CreatedAt = i.CreatedAt.In(
					time.FixedZone("Test", 3600),
				)
			},
			ErrInvalidTimestamp,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := testIncident(t)

			tc.modify(&record)

			if err := record.Validate(); !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, received %v",
					tc.expected,
					err,
				)
			}
		})
	}
}

func TestNewIncidentRejectsMissingTitle(t *testing.T) {
	record, err := New(
		CreateInput{},
		testInvestigator(),
	)

	if !errors.Is(err, ErrInvalidTitle) {
		t.Fatalf("unexpected error: %v", err)
	}

	if record.ID != "" {
		t.Error("invalid incident was returned")
	}
}

func TestIncidentJSONRoundTrip(t *testing.T) {
	original := testIncident(t)

	data, err := json.Marshal(original)

	if err != nil {
		t.Fatal(err)
	}

	var restored Incident

	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}

	if err := restored.Validate(); err != nil {
		t.Fatal(err)
	}

	if restored.ID != original.ID ||
		restored.Revision != original.Revision ||
		restored.Metadata != original.Metadata ||
		restored.Settings != original.Settings ||
		!restored.CreatedAt.Equal(original.CreatedAt) ||
		!restored.UpdatedAt.Equal(original.UpdatedAt) {
		t.Error("incident JSON round trip changed data")
	}
}

func TestIncidentDuplicateCaseNumbers(t *testing.T) {
	first := testIncident(t)
	second := testIncident(t)

	if first.Metadata.CaseNumber != second.Metadata.CaseNumber {
		t.Fatal("test requires identical case numbers")
	}

	if first.ID == second.ID {
		t.Error("separate incidents share an identifier")
	}
}
