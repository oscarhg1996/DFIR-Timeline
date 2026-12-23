package hunt

import (
	"reflect"
	"slices"
	"testing"
)

func TestMergeRepeatedImport(t *testing.T) {
	imported := testImport(t)

	record := testHunt(t)

	first, err := ApplyImport(record, imported)

	if err != nil {
		t.Fatal(err)
	}

	second, err := ApplyImport(first, imported)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(
		first.Intelligence,
		second.Intelligence,
	) {
		t.Fatal("repeated import duplicated intelligence")
	}
}

func TestMergeAdditionalSources(t *testing.T) {
	record := testHunt(t)

	imported := testImport(t)

	first, err := ApplyImport(record, imported)

	if err != nil {
		t.Fatal(err)
	}

	additional := IntelligenceImport{
		SchemaVersion: 1,
		Intelligence: Intelligence{
			Summary: "Additional research findings",
			Sources: []Source{
				{
					ID:        "SRC-001",
					Title:     "Additional advisory",
					Publisher: "Synthetic research",
					URL:       "https://example.com/additional",
				},
			},
			IOCs: []Indicator{
				{
					ID:          "IOC-001",
					Type:        "domain",
					Value:       "malicious.example",
					Description: "Reported by another source",
					SourceIDs:   []string{"SRC-001"},
				},
				{
					ID:        "IOC-003",
					Type:      "domain",
					Value:     "additional.example",
					SourceIDs: []string{"SRC-001"},
				},
			},
		},
	}

	second, err := ApplyImport(first, additional)

	if err != nil {
		t.Fatal(err)
	}

	if len(second.Intelligence.Sources) != 2 {
		t.Fatal("additional source was not preserved")
	}

	if len(second.Intelligence.IOCs) != 3 {
		t.Fatal("incorrect merged indicator count")
	}

	newSourceID := second.Intelligence.Sources[1].ID

	if newSourceID == second.Intelligence.Sources[0].ID {
		t.Fatal("source identifier collision")
	}

	for _, indicator := range second.Intelligence.IOCs {
		if indicator.Value == "malicious.example" {
			if len(indicator.SourceIDs) != 2 ||
				!slices.Contains(
					indicator.SourceIDs,
					newSourceID,
				) {
				t.Fatal("indicator source references lost")
			}
		}

		if indicator.Value == "additional.example" {
			if len(indicator.SourceIDs) != 1 ||
				indicator.SourceIDs[0] != newSourceID {
				t.Fatal("new indicator references wrong source")
			}
		}
	}

	if len(first.Intelligence.IOCs) != 2 ||
		len(first.Intelligence.IOCs[0].SourceIDs) != 1 {
		t.Fatal("merge modified the original intelligence")
	}
}

func TestMergePreservesAssessment(t *testing.T) {
	record := testHunt(t)

	record.Assessment.Conclusion = "Existing analyst findings"

	first, err := ApplyImport(record, testImport(t))

	if err != nil {
		t.Fatal(err)
	}

	second, err := ApplyImport(first, testImport(t))

	if err != nil {
		t.Fatal(err)
	}

	if second.Assessment != record.Assessment ||
		second.Metadata != record.Metadata ||
		!reflect.DeepEqual(
			second.Activities,
			record.Activities,
		) {
		t.Fatal("import modified protected investigation data")
	}
}
