package incident

import (
	"errors"
)

var ErrDuplicateIncident = errors.New(
	"similar investigation already exists",
)

// DuplicateError contains information needed to resolve
// an incident creation conflict.
type DuplicateError struct {
	Matches        []DuplicateMatch `json:"matches"`
	SuggestedTitle string           `json:"suggested_title"`
}

func (e *DuplicateError) Error() string {
	return ErrDuplicateIncident.Error()
}

func (e *DuplicateError) Unwrap() error {
	return ErrDuplicateIncident
}
