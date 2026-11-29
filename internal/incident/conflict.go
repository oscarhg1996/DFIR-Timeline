package incident

import "errors"

var ErrDuplicateIncident = errors.New(
	"similar investigation already exists",
)

// DuplicateError contains information needed to resolve
// an incident creation or update conflict.
type DuplicateError struct {
	Matches        []DuplicateMatch `json:"matches"`
	SuggestedTitle string           `json:"suggested_title"`
	Fingerprint    string           `json:"conflict_fingerprint,omitempty"`
}

func (e *DuplicateError) Error() string {
	return ErrDuplicateIncident.Error()
}

func (e *DuplicateError) Unwrap() error {
	return ErrDuplicateIncident
}
