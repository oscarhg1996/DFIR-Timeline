package incident

import (
	"strings"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

// New creates a validated incident in memory.
// It does not perform filesystem operations.
func New(
	input CreateInput,
	investigator profile.Investigator,
) (Incident, error) {
	identifier, err := generateIncidentID()

	if err != nil {
		return Incident{}, err
	}

	return newIncident(
		input,
		investigator,
		identifier,
		time.Now(),
	)
}

func newIncident(
	input CreateInput,
	investigator profile.Investigator,
	identifier string,
	now time.Time,
) (Incident, error) {
	severity := input.Severity

	if severity == "" {
		severity = SeverityUnassigned
	}

	timezone := strings.TrimSpace(input.DisplayTimezone)

	if timezone == "" {
		timezone = "UTC"
	}

	timestamp := now.UTC()

	record := Incident{
		SchemaVersion: SchemaVersion,
		ID:            identifier,
		Revision:      1,

		Metadata: Metadata{
			Title:        strings.TrimSpace(input.Title),
			CaseNumber:   strings.TrimSpace(input.CaseNumber),
			Description:  input.Description,
			Severity:     severity,
			Status:       StatusOpen,
			Disposition:  DispositionUndetermined,
			Investigator: investigator,
		},

		Settings: Settings{
			DisplayTimezone: timezone,
		},

		CreatedAt: timestamp,
		UpdatedAt: timestamp,
	}

	if err := record.Validate(); err != nil {
		return Incident{}, err
	}

	return record, nil
}
