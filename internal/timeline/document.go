package timeline

import (
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

const (
	MaxEvents       = 10000
	MaxAuditEntries = 50000
	MaxDocumentSize = 64 * 1024 * 1024
)

var (
	ErrInvalidDocument      = errors.New("invalid timeline document")
	ErrEventNotFound        = errors.New("timeline event not found")
	ErrEventConflict        = errors.New("timeline event revision conflict")
	ErrTimelineConflict     = errors.New("timeline revision conflict")
	ErrTimelineLimit        = errors.New("timeline capacity exceeded")
	ErrConfirmationRequired = errors.New("explicit confirmation required")
)

var idPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
)

type AuditAction string

const (
	AuditCreated AuditAction = "event_created"
	AuditUpdated AuditAction = "event_updated"
	AuditDeleted AuditAction = "event_deleted"
)

type AuditEntry struct {
	Sequence     uint64               `json:"sequence"`
	Action       AuditAction          `json:"action"`
	EventID      string               `json:"event_id"`
	Investigator profile.Investigator `json:"investigator"`
	Timestamp    time.Time            `json:"timestamp"`
	Before       *Event               `json:"before,omitempty"`
	After        *Event               `json:"after,omitempty"`
}

type Document struct {
	SchemaVersion int          `json:"schema_version"`
	IncidentID    string       `json:"incident_id"`
	Revision      uint64       `json:"revision"`
	Events        []Event      `json:"events"`
	Audit         []AuditEntry `json:"audit"`
}

func NewDocument(incidentID string) (Document, error) {
	if !idPattern.MatchString(incidentID) {
		return Document{}, ErrInvalidDocument
	}

	return Document{
		SchemaVersion: SchemaVersion,
		IncidentID:    incidentID,
		Revision:      0,
		Events:        make([]Event, 0),
		Audit:         make([]AuditEntry, 0),
	}, nil
}

func (d Document) clone() Document {
	result := d

	result.Events = make([]Event, len(d.Events))
	for i, event := range d.Events {
		result.Events[i] = event.clone()
	}

	result.Audit = make([]AuditEntry, len(d.Audit))
	copy(result.Audit, d.Audit)

	for i := range result.Audit {
		if result.Audit[i].Before != nil {
			before := result.Audit[i].Before.clone()
			result.Audit[i].Before = &before
		}

		if result.Audit[i].After != nil {
			after := result.Audit[i].After.clone()
			result.Audit[i].After = &after
		}
	}

	return result
}

func (d Document) eventIndex(id string) int {
	for i := range d.Events {
		if d.Events[i].ID == id {
			return i
		}
	}

	return -1
}

func (d Document) checkMutation(
	expectedRevision uint64,
	now time.Time,
	investigator profile.Investigator,
) error {
	if d.Revision != expectedRevision {
		return ErrTimelineConflict
	}

	if len(d.Audit) >= MaxAuditEntries ||
		d.Revision == ^uint64(0) {
		return ErrTimelineLimit
	}

	if !validInvestigator(investigator) ||
		now.IsZero() ||
		now.UTC().Year() < 1 ||
		now.UTC().Year() > 9999 {
		return ErrInvalidEvent
	}

	if len(d.Audit) > 0 &&
		now.Before(d.Audit[len(d.Audit)-1].Timestamp) {
		return ErrInvalidEvent
	}

	return nil
}

func (d Document) appendAudit(
	action AuditAction,
	id string,
	investigator profile.Investigator,
	now time.Time,
	before *Event,
	after *Event,
) Document {
	d.Revision++

	d.Audit = append(d.Audit, AuditEntry{
		Sequence:     d.Revision,
		Action:       action,
		EventID:      id,
		Investigator: investigator,
		Timestamp:    now.UTC(),
		Before:       before,
		After:        after,
	})

	SortEvents(d.Events)

	return d
}

func (d Document) Add(
	expectedRevision uint64,
	input EventInput,
	investigator profile.Investigator,
	now time.Time,
) (Document, error) {
	if err := d.checkMutation(
		expectedRevision, now, investigator,
	); err != nil {
		return Document{}, err
	}

	if len(d.Events) >= MaxEvents {
		return Document{}, ErrTimelineLimit
	}

	event, err := NewEvent(input, investigator, now)

	if err != nil {
		return Document{}, err
	}

	for _, entry := range d.Audit {
		if entry.EventID == event.ID {
			return Document{}, ErrEventConflict
		}
	}

	next := d.clone()
	next.Events = append(next.Events, event.clone())

	return next.appendAudit(
		AuditCreated,
		event.ID,
		investigator,
		now,
		nil,
		&event,
	), nil
}

func (d Document) Edit(
	expectedRevision uint64,
	id string,
	expectedEventRevision uint64,
	input EventInput,
	investigator profile.Investigator,
	now time.Time,
) (Document, error) {
	if err := d.checkMutation(
		expectedRevision, now, investigator,
	); err != nil {
		return Document{}, err
	}

	index := d.eventIndex(id)

	if index < 0 {
		return Document{}, ErrEventNotFound
	}

	before := d.Events[index].clone()

	if before.Revision != expectedEventRevision {
		return Document{}, ErrEventConflict
	}

	if before.Revision == ^uint64(0) ||
		now.Before(before.UpdatedAt) {
		return Document{}, ErrInvalidEventRevision
	}

	var preserved *SourceTimestamp

	if input.Timestamp.Date == before.Timestamp.Date &&
		input.Timestamp.Time == before.Timestamp.Time &&
		input.Timestamp.Timezone == before.Timestamp.Timezone {

		if input.Timestamp.UTCOffset == "" {
			preserved = &before.Timestamp
		} else {
			offset, err := parseOffset(input.Timestamp.UTCOffset)

			if err != nil {
				return Document{}, err
			}

			if offset == before.Timestamp.OffsetSeconds {
				preserved = &before.Timestamp
			}
		}
	}

	after, err := newEvent(
		input, investigator, now, preserved,
	)

	if err != nil {
		return Document{}, err
	}

	if input.PresentationColor == nil {
		after.PresentationColor = before.PresentationColor
	}

	// Ordinary edits preserve existing attachments.
	if input.Attachments == nil {
		after.Attachments = cloneAttachments(before.Attachments)
	}

	// Omitted references preserve existing evidence URLs.
	// An explicit empty list removes all URL associations.
	if input.References == nil {
		after.References = cloneReferences(before.References)
	}

	// Omitted tags preserve existing assignments.
	// An explicit empty list removes all assignments.
	if input.Tags == nil {
		after.Tags = cloneTags(before.Tags)
	}

	// Omitted classifications preserve existing assignments.
	// An explicit empty list removes all assignments.
	if input.AttackTechniques == nil {
		after.AttackTechniques = cloneAttackTechniques(
			before.AttackTechniques,
		)
	}

	after.ID = before.ID
	after.CreatedAt = before.CreatedAt
	after.CreatedBy = before.CreatedBy

	if after.Title == before.Title &&
		after.Description == before.Description &&
		after.EvidenceSource == before.EvidenceSource &&
		after.HiddenFromPresentation == before.HiddenFromPresentation &&
		after.PresentationColor == before.PresentationColor &&
		after.Timestamp == before.Timestamp &&
		slices.Equal(after.AttackTechniques, before.AttackTechniques) &&
		slices.Equal(after.Tags, before.Tags) &&
		slices.Equal(after.References, before.References) &&
		slices.Equal(after.Attachments, before.Attachments) {
		return d.clone(), nil
	}

	after.Revision = before.Revision + 1

	next := d.clone()
	next.Events[index] = after.clone()

	return next.appendAudit(
		AuditUpdated,
		id,
		investigator,
		now,
		&before,
		&after,
	), nil
}

func (d Document) Delete(
	expectedRevision uint64,
	id string,
	expectedEventRevision uint64,
	confirm bool,
	investigator profile.Investigator,
	now time.Time,
) (Document, error) {
	if !confirm {
		return Document{}, ErrConfirmationRequired
	}

	if err := d.checkMutation(
		expectedRevision, now, investigator,
	); err != nil {
		return Document{}, err
	}

	index := d.eventIndex(id)

	if index < 0 {
		return Document{}, ErrEventNotFound
	}

	before := d.Events[index].clone()

	if before.Revision != expectedEventRevision {
		return Document{}, ErrEventConflict
	}

	next := d.clone()

	next.Events = append(
		next.Events[:index],
		next.Events[index+1:]...,
	)

	return next.appendAudit(
		AuditDeleted,
		id,
		investigator,
		now,
		&before,
		nil,
	), nil
}
