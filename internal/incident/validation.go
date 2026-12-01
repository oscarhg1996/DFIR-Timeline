package incident

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"

	_ "time/tzdata"
)

const (
	MaxTitleLength       = 250
	MaxCaseNumberLength  = 100
	MaxDescriptionLength = 20000
	MaxTimezoneLength    = 128
)

var (
	ErrInvalidTitle        = errors.New("invalid incident title")
	ErrInvalidCaseNumber   = errors.New("invalid case number")
	ErrInvalidDescription  = errors.New("invalid incident description")
	ErrInvalidSeverity     = errors.New("invalid incident severity")
	ErrInvalidStatus       = errors.New("invalid incident status")
	ErrInvalidDisposition  = errors.New("invalid incident disposition")
	ErrInvalidTimezone     = errors.New("invalid display timezone")
	ErrInvalidInvestigator = errors.New("invalid investigator")
	ErrInvalidID           = errors.New("invalid incident identifier")
	ErrInvalidSchema       = errors.New("unsupported incident schema")
	ErrInvalidRevision     = errors.New("invalid incident revision")
	ErrInvalidTimestamp    = errors.New("invalid incident timestamp")
)

var incidentIDPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
)

func validText(
	value string,
	maxLength int,
	required bool,
	multiline bool,
) bool {
	if !utf8.ValidString(value) {
		return false
	}

	if utf8.RuneCountInString(value) > maxLength {
		return false
	}

	if required && strings.TrimSpace(value) == "" {
		return false
	}

	for _, char := range value {
		if multiline &&
			(char == '\n' || char == '\r' || char == '\t') {
			continue
		}

		if unicode.IsControl(char) {
			return false
		}
	}

	return true
}

func validSeverity(value Severity) bool {
	switch value {
	case SeverityUnassigned,
		SeverityInformational,
		SeverityLow,
		SeverityMedium,
		SeverityHigh,
		SeverityCritical:
		return true
	default:
		return false
	}
}

func validStatus(value Status) bool {
	switch value {
	case StatusOpen,
		StatusInProgress,
		StatusOnHold,
		StatusClosed:
		return true
	default:
		return false
	}
}

func validDisposition(value Disposition) bool {
	switch value {
	case DispositionUndetermined,
		DispositionTruePositive,
		DispositionFalsePositive,
		DispositionBenignPositive,
		DispositionInconclusive:
		return true
	default:
		return false
	}
}

func validTimezone(value string) bool {
	if value == "" ||
		value == "Local" ||
		len(value) > MaxTimezoneLength ||
		strings.Contains(value, "\\") {
		return false
	}

	_, err := time.LoadLocation(value)

	return err == nil
}

// Validate checks the integrity of an incident record.
func (i Incident) Validate() error {
	if i.SchemaVersion != SchemaVersion {
		return ErrInvalidSchema
	}

	if !incidentIDPattern.MatchString(i.ID) {
		return ErrInvalidID
	}

	if i.Revision == 0 {
		return ErrInvalidRevision
	}

	if !validText(
		i.Metadata.Title,
		MaxTitleLength,
		true,
		false,
	) || strings.TrimSpace(i.Metadata.Title) != i.Metadata.Title {
		return ErrInvalidTitle
	}

	if !validText(
		i.Metadata.CaseNumber,
		MaxCaseNumberLength,
		false,
		false,
	) || strings.TrimSpace(i.Metadata.CaseNumber) != i.Metadata.CaseNumber {
		return ErrInvalidCaseNumber
	}

	if !validText(
		i.Metadata.Description,
		MaxDescriptionLength,
		false,
		true,
	) {
		return ErrInvalidDescription
	}

	if !validSeverity(i.Metadata.Severity) {
		return ErrInvalidSeverity
	}

	if !validStatus(i.Metadata.Status) {
		return ErrInvalidStatus
	}

	if !validDisposition(i.Metadata.Disposition) {
		return ErrInvalidDisposition
	}

	investigator, err := profile.NewInvestigator(
		i.Metadata.Investigator.FirstName,
		i.Metadata.Investigator.LastName,
	)

	if err != nil ||
		investigator != i.Metadata.Investigator {
		return ErrInvalidInvestigator
	}

	if !validTimezone(i.Settings.DisplayTimezone) {
		return ErrInvalidTimezone
	}

	if i.CreatedAt.IsZero() ||
		i.UpdatedAt.IsZero() ||
		i.CreatedAt.Location() != time.UTC ||
		i.UpdatedAt.Location() != time.UTC ||
		i.CreatedAt.Year() < 1 ||
		i.CreatedAt.Year() > 9999 ||
		i.UpdatedAt.Year() < 1 ||
		i.UpdatedAt.Year() > 9999 ||
		i.UpdatedAt.Before(i.CreatedAt) {
		return ErrInvalidTimestamp
	}

	return nil
}
