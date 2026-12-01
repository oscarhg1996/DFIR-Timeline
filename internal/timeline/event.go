package timeline

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

const (
	SchemaVersion        = 1
	MaxTitleLength       = 250
	MaxDescriptionLength = 20000
	MaxSourceLength      = 250
)

var (
	ErrInvalidEvent         = errors.New("invalid timeline event")
	ErrInvalidEventText     = errors.New("invalid event text")
	ErrInvalidEventRevision = errors.New(
		"invalid event revision",
	)
)

func ValidPresentationColor(value string) bool {
	switch value {
	case "", "gray", "blue", "green", "yellow",
		"orange", "red", "purple", "pink":
		return true
	default:
		return false
	}
}

type EventInput struct {
	AttackTechniques       []AttackTechnique `json:"attack_techniques,omitempty"`
	Tags                   []string          `json:"tags,omitempty"`
	References             []Reference       `json:"references,omitempty"`
	Attachments            []Attachment      `json:"attachments,omitempty"`
	PresentationColor      *string           `json:"presentation_color,omitempty"`
	Timestamp              TimestampInput    `json:"timestamp"`
	Title                  string            `json:"title"`
	Description            string            `json:"description"`
	EvidenceSource         string            `json:"evidence_source"`
	HiddenFromPresentation bool              `json:"hidden_from_presentation"`
}

type Event struct {
	AttackTechniques       []AttackTechnique    `json:"attack_techniques,omitempty"`
	Tags                   []string             `json:"tags,omitempty"`
	References             []Reference          `json:"references,omitempty"`
	Attachments            []Attachment         `json:"attachments,omitempty"`
	PresentationColor      string               `json:"presentation_color,omitempty"`
	ID                     string               `json:"event_id"`
	Revision               uint64               `json:"revision"`
	Timestamp              SourceTimestamp      `json:"timestamp"`
	Title                  string               `json:"title"`
	Description            string               `json:"description"`
	EvidenceSource         string               `json:"evidence_source"`
	HiddenFromPresentation bool                 `json:"hidden_from_presentation"`
	CreatedBy              profile.Investigator `json:"created_by"`
	UpdatedBy              profile.Investigator `json:"updated_by"`
	CreatedAt              time.Time            `json:"created_at"`
	UpdatedAt              time.Time            `json:"updated_at"`
}

func generateID() (string, error) {
	var id [16]byte

	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}

	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80

	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		id[:4], id[4:6], id[6:8],
		id[8:10], id[10:],
	), nil
}

func validText(
	value string,
	maximum int,
	required bool,
	multiline bool,
) bool {
	if !utf8.ValidString(value) ||
		utf8.RuneCountInString(value) > maximum {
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

		if unicode.IsControl(char) || char == '\ufffd' {
			return false
		}
	}

	return true
}

func validInvestigator(value profile.Investigator) bool {
	normalized, err := profile.NewInvestigator(
		value.FirstName, value.LastName,
	)

	return err == nil && normalized == value
}

func NewEvent(
	input EventInput,
	investigator profile.Investigator,
	now time.Time,
) (Event, error) {
	return newEvent(input, investigator, now, nil)
}

func newEvent(
	input EventInput,
	investigator profile.Investigator,
	now time.Time,
	preserved *SourceTimestamp,
) (Event, error) {
	if !validInvestigator(investigator) ||
		now.IsZero() ||
		now.UTC().Year() < 1 ||
		now.UTC().Year() > 9999 {
		return Event{}, ErrInvalidEvent
	}

	if !validText(input.Title, MaxTitleLength, true, false) ||
		!validText(input.Description, MaxDescriptionLength, false, true) ||
		!validText(input.EvidenceSource, MaxSourceLength, false, false) {
		return Event{}, ErrInvalidEventText
	}

	if err := ValidateAttackTechniques(input.AttackTechniques); err != nil {
		return Event{}, err
	}

	if err := ValidateTags(input.Tags); err != nil {
		return Event{}, err
	}

	if err := ValidateReferences(input.References); err != nil {
		return Event{}, err
	}

	if err := ValidateAttachments(input.Attachments); err != nil {
		return Event{}, err
	}

	color := ""

	if input.PresentationColor != nil {
		color = *input.PresentationColor

		if !ValidPresentationColor(color) {
			return Event{}, ErrInvalidEventText
		}

		if color == "gray" {
			color = ""
		}
	}

	var timestamp SourceTimestamp

	if preserved != nil {
		timestamp = *preserved
	} else {
		normalized, err := NormalizeTimestamp(input.Timestamp)
		if err != nil {
			return Event{}, err
		}
		timestamp = normalized
	}

	id, err := generateID()

	if err != nil {
		return Event{}, err
	}

	return Event{
		AttackTechniques:       cloneAttackTechniques(input.AttackTechniques),
		Tags:                   cloneTags(input.Tags),
		References:             cloneReferences(input.References),
		Attachments:            cloneAttachments(input.Attachments),
		ID:                     id,
		Revision:               1,
		Timestamp:              timestamp,
		Title:                  strings.TrimSpace(input.Title),
		Description:            input.Description,
		EvidenceSource:         strings.TrimSpace(input.EvidenceSource),
		HiddenFromPresentation: input.HiddenFromPresentation,
		PresentationColor:      color,
		CreatedBy:              investigator,
		UpdatedBy:              investigator,
		CreatedAt:              now.UTC(),
		UpdatedAt:              now.UTC(),
	}, nil
}

// SortEvents orders events by their authoritative UTC
// timestamp. Identical timestamps use the event ID
// as a deterministic secondary ordering key.
func SortEvents(events []Event) {
	sort.Slice(events, func(i, j int) bool {
		a := events[i]
		b := events[j]

		if a.Timestamp.UTC.Equal(b.Timestamp.UTC) {
			return a.ID < b.ID
		}

		return a.Timestamp.UTC.Before(b.Timestamp.UTC)
	})
}

func (e Event) Equal(other Event) bool {
	return e.ID == other.ID &&
		e.Revision == other.Revision &&
		e.Timestamp == other.Timestamp &&
		e.Title == other.Title &&
		e.Description == other.Description &&
		e.EvidenceSource == other.EvidenceSource &&
		e.HiddenFromPresentation == other.HiddenFromPresentation &&
		e.PresentationColor == other.PresentationColor &&
		e.CreatedBy == other.CreatedBy &&
		e.UpdatedBy == other.UpdatedBy &&
		e.CreatedAt == other.CreatedAt &&
		e.UpdatedAt == other.UpdatedAt &&
		slices.Equal(e.AttackTechniques, other.AttackTechniques) &&
		slices.Equal(e.Tags, other.Tags) &&
		slices.Equal(e.References, other.References) &&
		slices.Equal(e.Attachments, other.Attachments)
}

func (e Event) clone() Event {
	e.AttackTechniques = cloneAttackTechniques(e.AttackTechniques)
	e.Tags = cloneTags(e.Tags)
	e.References = cloneReferences(e.References)
	e.Attachments = cloneAttachments(e.Attachments)
	return e
}
