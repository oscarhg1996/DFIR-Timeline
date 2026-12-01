package incident

import (
	"strings"
	"time"
)

type DuplicateMatch struct {
	IncidentID        string `json:"incident_id"`
	Title             string `json:"title"`
	CaseNumber        string `json:"case_number"`
	TitleMatches      bool   `json:"title_matches"`
	CaseNumberMatches bool   `json:"case_number_matches"`
}

// FindDuplicates identifies matching incident metadata.
// It does not access or modify the filesystem.
func FindDuplicates(
	candidate Incident,
	existing []Incident,
) []DuplicateMatch {
	matches := make([]DuplicateMatch, 0)

	title := strings.TrimSpace(
		candidate.Metadata.Title,
	)

	caseNumber := strings.TrimSpace(
		candidate.Metadata.CaseNumber,
	)

	for _, record := range existing {
		if candidate.ID == record.ID {
			continue
		}

		titleMatches := strings.EqualFold(
			title,
			strings.TrimSpace(record.Metadata.Title),
		)

		caseNumberMatches := caseNumber != "" &&
			strings.EqualFold(
				caseNumber,
				strings.TrimSpace(record.Metadata.CaseNumber),
			)

		if !titleMatches && !caseNumberMatches {
			continue
		}

		matches = append(matches, DuplicateMatch{
			IncidentID:        record.ID,
			Title:             record.Metadata.Title,
			CaseNumber:        record.Metadata.CaseNumber,
			TitleMatches:      titleMatches,
			CaseNumberMatches: caseNumberMatches,
		})
	}

	return matches
}

// SuggestDatedTitle proposes an alternative incident title.
// The investigator must explicitly accept the suggestion.
func SuggestDatedTitle(
	title string,
	date time.Time,
) string {
	suffix := " - " + date.Format("2006-01-02")

	characters := []rune(strings.TrimSpace(title))

	available := MaxTitleLength - len([]rune(suffix))

	if len(characters) > available {
		characters = characters[:available]
	}

	return strings.TrimSpace(string(characters)) + suffix
}
