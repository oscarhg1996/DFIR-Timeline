package incident

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrRevisionConflict = errors.New(
		"incident revision conflict",
	)

	ErrRevisionExhausted = errors.New(
		"incident revision limit reached",
	)
)

// RevisionConflictError describes a stale modification.
type RevisionConflictError struct {
	Expected uint64 `json:"expected_revision"`
	Current  uint64 `json:"current_revision"`
}

func (e *RevisionConflictError) Error() string {
	return ErrRevisionConflict.Error()
}

func (e *RevisionConflictError) Unwrap() error {
	return ErrRevisionConflict
}

// UpdateInput contains editable incident metadata.
// Internal identifiers and creation information cannot
// be modified through this structure.
type UpdateInput struct {
	Title           string
	CaseNumber      string
	Description     string
	Severity        Severity
	Status          Status
	Disposition     Disposition
	DisplayTimezone string
}

// prepareUpdate creates a validated candidate revision.
// It does not modify the original record or persist changes.
func prepareUpdate(
	current Incident,
	expectedRevision uint64,
	input UpdateInput,
	now time.Time,
) (Incident, error) {
	if err := current.Validate(); err != nil {
		return Incident{}, err
	}

	if current.Revision != expectedRevision {
		return Incident{}, &RevisionConflictError{
			Expected: expectedRevision,
			Current:  current.Revision,
		}
	}

	updated := current

	updated.Metadata.Title = strings.TrimSpace(input.Title)
	updated.Metadata.CaseNumber = strings.TrimSpace(input.CaseNumber)
	updated.Metadata.Description = input.Description
	updated.Metadata.Severity = input.Severity
	updated.Metadata.Status = input.Status
	updated.Metadata.Disposition = input.Disposition

	updated.Settings.DisplayTimezone = strings.TrimSpace(
		input.DisplayTimezone,
	)

	if err := updated.Validate(); err != nil {
		return Incident{}, err
	}

	// Identical submissions do not create unnecessary revisions.
	if updated.Metadata == current.Metadata &&
		updated.Settings == current.Settings {
		return current, nil
	}

	if current.Revision == ^uint64(0) {
		return Incident{}, ErrRevisionExhausted
	}

	timestamp := now.UTC()

	// Reject a backward clock movement rather than silently
	// generating an earlier modification timestamp.
	if timestamp.Before(current.UpdatedAt) {
		return Incident{}, ErrInvalidTimestamp
	}

	updated.Revision = current.Revision + 1
	updated.UpdatedAt = timestamp

	if err := updated.Validate(); err != nil {
		return Incident{}, err
	}

	return updated, nil
}
