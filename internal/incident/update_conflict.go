package incident

import (
	"strings"
)

// checkUpdateDuplicatesLocked detects newly introduced
// metadata conflicts. The caller must hold the Store mutex.
func (s *Store) checkUpdateDuplicatesLocked(
	current Incident,
	updated Incident,
) error {
	titleChanged := !strings.EqualFold(
		current.Metadata.Title,
		updated.Metadata.Title,
	)

	caseNumberChanged := !strings.EqualFold(
		current.Metadata.CaseNumber,
		updated.Metadata.CaseNumber,
	)

	if !titleChanged && !caseNumberChanged {
		return nil
	}

	existing, err := s.listLocked()
	if err != nil {
		return err
	}

	records := make([]Incident, 0, len(existing))

	for _, stored := range existing {
		records = append(records, stored.Record)
	}

	matches := FindDuplicates(updated, records)

	conflicts := make([]DuplicateMatch, 0)

	titleConflict := false

	for _, match := range matches {
		match.TitleMatches =
			match.TitleMatches && titleChanged

		match.CaseNumberMatches =
			match.CaseNumberMatches && caseNumberChanged

		if !match.TitleMatches && !match.CaseNumberMatches {
			continue
		}

		if match.TitleMatches {
			titleConflict = true
		}

		conflicts = append(conflicts, match)
	}

	if len(conflicts) == 0 {
		return nil
	}

	suggestedTitle := ""

	if titleConflict {
		suggestedTitle = SuggestDatedTitle(
			updated.Metadata.Title,
			updated.UpdatedAt,
		)
	}

	return &DuplicateError{
		Matches:        conflicts,
		SuggestedTitle: suggestedTitle,
	}
}
