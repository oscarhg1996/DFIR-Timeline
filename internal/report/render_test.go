package report

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

func syntheticMetadata() Metadata {
	return Metadata{
		Title:           "Account Takeover Investigation",
		CaseNumber:      "TEST-001",
		Investigator:    "José García",
		DisplayTimezone: "America/New_York",
		GeneratedAt: time.Date(
			2026, 12, 1, 15, 0, 0, 0, time.UTC,
		),
	}
}

func syntheticEvents() []timeline.Event {
	return []timeline.Event{
		{
			ID:                "b",
			Title:             "Account disabled",
			Description:       "Account contained by investigator.",
			PresentationColor: "green",
			Timestamp: timeline.SourceTimestamp{
				UTC: time.Date(
					2026, 12, 1, 15, 34, 17, 0, time.UTC,
				),
				Precision: "second",
			},
		},
		{
			ID:                     "c",
			Title:                  "HIDDEN SYNTHETIC EVENT",
			HiddenFromPresentation: true,
			Timestamp: timeline.SourceTimestamp{
				UTC: time.Date(
					2026, 12, 1, 15, 20, 0, 0, time.UTC,
				),
				Precision: "minute",
			},
		},
		{
			ID:                "a",
			Title:             "Phishing email received",
			Description:       "Investigación de correo electrónico.",
			EvidenceSource:    "Email gateway",
			PresentationColor: "red",
			Tags:              []string{"Phishing", "Email Activity"},
			Timestamp: timeline.SourceTimestamp{
				UTC: time.Date(
					2026, 12, 1, 15, 14, 22, 123456789,
					time.UTC,
				),
				Precision: "fraction-9",
			},
		},
	}
}

func TestReportVisibilityAndOrdering(t *testing.T) {
	events := syntheticEvents()

	report, err := NewReport(
		syntheticMetadata(), events,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(report.Events) != 2 ||
		report.Events[0].Title != "Phishing email received" ||
		report.Events[1].Title != "Account disabled" {
		t.Fatal("visibility or chronological ordering failed")
	}

	if report.Events[0].Time !=
		"10:14:22.123456789 EST -05:00" {
		t.Fatal("timezone or timestamp precision incorrect")
	}

	if events[0].Title != "Account disabled" {
		t.Fatal("original timeline was modified")
	}

	report.Events[0].Tags[0] = "Modified"

	if events[2].Tags[0] != "Phishing" {
		t.Fatal("report tags share original storage")
	}
}

func TestReportDaylightSaving(t *testing.T) {
	events := syntheticEvents()

	events[2].Timestamp.UTC = time.Date(
		2026, 7, 1, 15, 14, 22, 0, time.UTC,
	)

	report, err := NewReport(
		syntheticMetadata(), events,
	)

	if err != nil {
		t.Fatal(err)
	}

	if report.Events[0].Time !=
		"11:14:22.000000000 EDT -04:00" {
		t.Fatal("daylight saving conversion failed")
	}
}

func TestReportInvalidTimezone(t *testing.T) {
	metadata := syntheticMetadata()
	metadata.DisplayTimezone = "Invalid/Timezone"

	if _, err := NewReport(
		metadata, syntheticEvents(),
	); !errors.Is(err, ErrInvalidReport) {
		t.Fatal("invalid timezone accepted")
	}
}

func TestReportCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Render(ctx, Report{})

	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled export was not rejected")
	}
}

func TestReportTextLimit(t *testing.T) {
	report := Report{
		Events: []Event{
			{
				Description: strings.Repeat(
					"a", MaxReportTextBytes+1,
				),
			},
		},
	}

	_, err := Render(context.Background(), report)

	if !errors.Is(err, ErrReportTooLarge) {
		t.Fatal("oversized report accepted")
	}
}

func TestReportPDF(t *testing.T) {
	report, err := NewReport(
		syntheticMetadata(), syntheticEvents(),
	)

	if err != nil {
		t.Fatal(err)
	}

	report.Events[0].Attachments = []string{
		"Email-Headers.txt",
	}

	report.Events[0].References = []Reference{
		{
			Label: "Investigation reference",
			URL:   "https://example.invalid/synthetic",
		},
	}

	report.Events[0].Description += "\n\n" +
		strings.Repeat(
			"Synthetic investigation details for pagination testing. ",
			180,
		)

	data, err := Render(context.Background(), report)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(data, []byte("%PDF-")) ||
		!bytes.HasSuffix(
			bytes.TrimSpace(data), []byte("%%EOF"),
		) {
		t.Fatal("invalid PDF boundaries")
	}

	if output := os.Getenv("DFIR_TEST_PDF"); output != "" {
		if err := os.WriteFile(output, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReportEmptyTimeline(t *testing.T) {
	report, err := NewReport(
		syntheticMetadata(), nil,
	)

	if err != nil {
		t.Fatal(err)
	}

	data, err := Render(context.Background(), report)

	if err != nil || len(data) == 0 {
		t.Fatal("empty timeline export failed", err)
	}
}
