package incident

import (
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

const SchemaVersion = 1

type Severity string

const (
	SeverityUnassigned    Severity = "unassigned"
	SeverityInformational Severity = "informational"
	SeverityLow           Severity = "low"
	SeverityMedium        Severity = "medium"
	SeverityHigh          Severity = "high"
	SeverityCritical      Severity = "critical"
)

type Status string

const (
	StatusOpen       Status = "open"
	StatusInProgress Status = "in_progress"
	StatusOnHold     Status = "on_hold"
	StatusClosed     Status = "closed"
)

type Disposition string

const (
	DispositionUndetermined   Disposition = "undetermined"
	DispositionTruePositive   Disposition = "true_positive"
	DispositionFalsePositive  Disposition = "false_positive"
	DispositionBenignPositive Disposition = "benign_positive"
	DispositionInconclusive   Disposition = "inconclusive"
)

// Metadata contains investigator-defined incident information.
type Metadata struct {
	Title        string               `json:"title"`
	CaseNumber   string               `json:"case_number"`
	Description  string               `json:"description"`
	Severity     Severity             `json:"severity"`
	Status       Status               `json:"status"`
	Disposition  Disposition          `json:"disposition"`
	Investigator profile.Investigator `json:"investigator"`
}

// Settings contains incident-specific display preferences.
type Settings struct {
	DisplayTimezone string `json:"display_timezone"`
}

// Incident represents the persistent investigation record.
type Incident struct {
	SchemaVersion int       `json:"schema_version"`
	ID            string    `json:"incident_id"`
	Revision      uint64    `json:"revision"`
	Metadata      Metadata  `json:"metadata"`
	Settings      Settings  `json:"settings"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CreateInput contains investigator-supplied creation fields.
// Application-generated fields are deliberately excluded.
type CreateInput struct {
	Title           string
	CaseNumber      string
	Description     string
	Severity        Severity
	DisplayTimezone string
}
