package incident

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDuplicateTitleDetection(t *testing.T) {
	existing := testIncident(t)
	candidate := testIncident(t)

	candidate.Metadata.Title = strings.ToLower(
		existing.Metadata.Title,
	)

	candidate.Metadata.CaseNumber = "OTHER-001"

	matches := FindDuplicates(
		candidate,
		[]Incident{existing},
	)

	if len(matches) != 1 {
		t.Fatal("expected one duplicate")
	}

	if !matches[0].TitleMatches ||
		matches[0].CaseNumberMatches {
		t.Error("incorrect duplicate classification")
	}

	if matches[0].IncidentID != existing.ID {
		t.Error("incorrect duplicate identifier")
	}
}

func TestDuplicateCaseNumberDetection(t *testing.T) {
	existing := testIncident(t)
	candidate := testIncident(t)

	candidate.Metadata.Title = "Different Investigation"

	matches := FindDuplicates(
		candidate,
		[]Incident{existing},
	)

	if len(matches) != 1 {
		t.Fatal("expected one duplicate")
	}

	if matches[0].TitleMatches ||
		!matches[0].CaseNumberMatches {
		t.Error("incorrect duplicate classification")
	}
}

func TestDuplicateTitleAndCaseNumber(t *testing.T) {
	existing := testIncident(t)
	candidate := testIncident(t)

	matches := FindDuplicates(
		candidate,
		[]Incident{existing},
	)

	if len(matches) != 1 {
		t.Fatal("expected one duplicate")
	}

	if !matches[0].TitleMatches ||
		!matches[0].CaseNumberMatches {
		t.Error("expected both duplicate classifications")
	}
}

func TestEmptyCaseNumbersAreNotDuplicates(t *testing.T) {
	existing := testIncident(t)
	candidate := testIncident(t)

	existing.Metadata.CaseNumber = ""
	candidate.Metadata.CaseNumber = ""
	candidate.Metadata.Title = "Different Investigation"

	matches := FindDuplicates(
		candidate,
		[]Incident{existing},
	)

	if len(matches) != 0 {
		t.Error("empty case numbers treated as duplicates")
	}
}

func TestDuplicateDetectionIgnoresSameIncident(t *testing.T) {
	record := testIncident(t)

	matches := FindDuplicates(
		record,
		[]Incident{record},
	)

	if len(matches) != 0 {
		t.Error("incident matched itself")
	}
}

func TestDuplicateDetectionNormalizesWhitespace(t *testing.T) {
	existing := testIncident(t)
	candidate := testIncident(t)

	candidate.Metadata.Title =
		"  " + existing.Metadata.Title + "  "

	candidate.Metadata.CaseNumber =
		" " + strings.ToLower(existing.Metadata.CaseNumber) + " "

	matches := FindDuplicates(
		candidate,
		[]Incident{existing},
	)

	if len(matches) != 1 ||
		!matches[0].TitleMatches ||
		!matches[0].CaseNumberMatches {
		t.Error("duplicate normalization failed")
	}
}

func TestDuplicateDetectionMultipleMatches(t *testing.T) {
	candidate := testIncident(t)
	first := testIncident(t)
	second := testIncident(t)

	matches := FindDuplicates(
		candidate,
		[]Incident{first, second},
	)

	if len(matches) != 2 {
		t.Error("multiple duplicates not returned")
	}
}

func TestSuggestDatedTitle(t *testing.T) {
	date := time.Date(
		2026, 11, 29, 12, 0, 0, 0, time.UTC,
	)

	suggested := SuggestDatedTitle(
		"PowerShell Activity",
		date,
	)

	if suggested != "PowerShell Activity - 2026-11-29" {
		t.Error("incorrect suggested title")
	}
}

func TestSuggestDatedTitleRespectsLengthLimit(t *testing.T) {
	date := time.Date(
		2026, 11, 29, 12, 0, 0, 0, time.UTC,
	)

	original := strings.Repeat("a", MaxTitleLength)

	suggested := SuggestDatedTitle(original, date)

	if utf8.RuneCountInString(suggested) > MaxTitleLength {
		t.Error("suggested title exceeds maximum length")
	}

	if !strings.HasSuffix(suggested, " - 2026-11-29") {
		t.Error("suggested title missing date")
	}
}

func TestSuggestDatedTitlePreservesUnicode(t *testing.T) {
	date := time.Date(
		2026, 11, 29, 12, 0, 0, 0, time.UTC,
	)

	suggested := SuggestDatedTitle(
		strings.Repeat("é", MaxTitleLength),
		date,
	)

	if !utf8.ValidString(suggested) {
		t.Error("suggestion contains invalid UTF8")
	}

	if utf8.RuneCountInString(suggested) > MaxTitleLength {
		t.Error("suggestion exceeds maximum length")
	}
}

func TestDatedTitleResolvesTitleConflict(t *testing.T) {
	existing := testIncident(t)
	candidate := testIncident(t)

	candidate.Metadata.CaseNumber = "OTHER-001"

	candidate.Metadata.Title = SuggestDatedTitle(
		candidate.Metadata.Title,
		candidate.CreatedAt,
	)

	matches := FindDuplicates(
		candidate,
		[]Incident{existing},
	)

	if len(matches) != 0 {
		t.Error("dated title still conflicts")
	}
}
