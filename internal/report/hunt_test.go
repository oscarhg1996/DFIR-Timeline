package report

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
)

func syntheticReportHunt(t *testing.T) hunt.Hunt {
	t.Helper()

	record, err := hunt.New(hunt.CreateInput{
		Title:        "Synthetic Threat Hunt",
		CaseNumber:   "TH-TEST-001",
		Investigator: "Test Analyst",
		Objective:    "Review reported indicators.",
		Scope:        "Endpoint network telemetry.",
	})

	if err != nil {
		t.Fatal(err)
	}

	record.Intelligence.Summary =
		"Synthetic phishing campaign."

	record.Intelligence.IOCs = []hunt.Indicator{
		{
			ID:    "IOC-001",
			Type:  "domain",
			Value: "malicious.example",
		},
	}

	var count uint64 = 0

	activity, err := hunt.NewActivity(hunt.ActivityInput{
		Title:         "Network review",
		Category:      "Network",
		Platform:      "Microsoft Defender XDR",
		QueryLanguage: "KQL",
		Query:         "DeviceNetworkEvents",
		Status:        hunt.ActivityCompleted,
		Disposition:   hunt.DispositionNoMatches,
		ResultCount:   &count,
		Findings:      "No matching network events.",
	})

	if err != nil {
		t.Fatal(err)
	}

	record.Activities = []hunt.Activity{activity}

	record.Assessment.Conclusion =
		"No matches in reviewed telemetry."

	return record
}

func TestHuntReportModes(t *testing.T) {
	record := syntheticReportHunt(t)

	for _, mode := range []HuntReportMode{
		HuntReportExecutive,
		HuntReportTechnical,
	} {
		t.Run(string(mode), func(t *testing.T) {
			blocks, err := buildHuntReport(
				record, mode, time.Now().UTC(),
			)

			if err != nil {
				t.Fatal(err)
			}

			lines := make([]string, 0, len(blocks))

			for _, block := range blocks {
				lines = append(lines, block.Text)
			}

			content := strings.Join(lines, "\n")

			for _, required := range []string{
				"Test Analyst",
				"Result count: 0",
				"No Matches",
				"No matching network events.",
				"No matches in reviewed telemetry.",
			} {
				if !strings.Contains(content, required) {
					t.Fatalf("missing report content: %s", required)
				}
			}

			technical := mode == HuntReportTechnical

			for _, value := range []string{
				"DeviceNetworkEvents",
				"malicious.example",
				"Technical Appendix",
			} {
				if strings.Contains(content, value) != technical {
					t.Fatalf("incorrect report mode content: %s", value)
				}
			}
		})
	}
}

func TestHuntReportPDF(t *testing.T) {
	record := syntheticReportHunt(t)

	for _, mode := range []HuntReportMode{
		HuntReportExecutive,
		HuntReportTechnical,
	} {
		t.Run(string(mode), func(t *testing.T) {
			data, err := RenderHunt(
				context.Background(),
				record,
				mode,
				time.Now().UTC(),
			)

			if err != nil {
				t.Fatal(err)
			}

			if !bytes.HasPrefix(data, []byte("%PDF-")) ||
				!bytes.Contains(data, []byte("%%EOF")) {
				t.Fatal("invalid PDF output")
			}
		})
	}
}

func TestHuntReportInvalidMode(t *testing.T) {
	_, err := RenderHunt(
		context.Background(),
		syntheticReportHunt(t),
		HuntReportMode("invalid"),
		time.Now().UTC(),
	)

	if !errors.Is(err, ErrInvalidReport) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestHuntReportCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	_, err := RenderHunt(
		ctx,
		syntheticReportHunt(t),
		HuntReportExecutive,
		time.Now().UTC(),
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}
}
