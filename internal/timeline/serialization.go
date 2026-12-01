package timeline

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
)

func validUTC(value time.Time) bool {
	return !value.IsZero() &&
		value.Location() == time.UTC &&
		value.Year() >= 1 &&
		value.Year() <= 9999
}

func (e Event) Validate() error {
	if err := ValidateAttackTechniques(e.AttackTechniques); err != nil {
		return err
	}
	if err := ValidateTags(e.Tags); err != nil {
		return err
	}
	if err := ValidateReferences(e.References); err != nil {
		return err
	}
	if err := ValidateAttachments(e.Attachments); err != nil {
		return err
	}
	if !ValidPresentationColor(e.PresentationColor) {
		return ErrInvalidEventText
	}
	if !idPattern.MatchString(e.ID) ||
		e.Revision == 0 ||
		!validInvestigator(e.CreatedBy) ||
		!validInvestigator(e.UpdatedBy) ||
		!validUTC(e.CreatedAt) ||
		!validUTC(e.UpdatedAt) ||
		e.UpdatedAt.Before(e.CreatedAt) {
		return ErrInvalidEvent
	}

	if !validText(e.Title, MaxTitleLength, true, false) ||
		strings.TrimSpace(e.Title) != e.Title ||
		!validText(e.Description, MaxDescriptionLength, false, true) ||
		!validText(e.EvidenceSource, MaxSourceLength, false, false) ||
		strings.TrimSpace(e.EvidenceSource) != e.EvidenceSource {
		return ErrInvalidEventText
	}

	input := TimestampInput{
		Date:     e.Timestamp.Date,
		Time:     e.Timestamp.Time,
		Timezone: e.Timestamp.Timezone,
	}

	wall, precision, err := parseWallTime(input)

	if err != nil ||
		!validText(input.Timezone, 128, true, false) ||
		input.Timezone == "Local" ||
		strings.Contains(input.Timezone, "\\") ||
		e.Timestamp.OffsetSeconds < -86400 ||
		e.Timestamp.OffsetSeconds > 86400 ||
		e.Timestamp.Precision != precision ||
		e.Timestamp.UTC.Location() != time.UTC ||
		e.Timestamp.UTC.Year() < 1 ||
		e.Timestamp.UTC.Year() > 9999 {
		return ErrInvalidSourceTimestamp
	}

	expected := wall.Add(
		-time.Duration(e.Timestamp.OffsetSeconds) * time.Second,
	)

	if !expected.Equal(e.Timestamp.UTC) {
		return ErrInvalidSourceTimestamp
	}

	if offsetPattern.MatchString(input.Timezone) {
		offset, err := parseOffset(input.Timezone)

		if err != nil || offset != e.Timestamp.OffsetSeconds {
			return ErrInvalidOffset
		}
	}

	if offset, explicit := explicitUSOffset(input.Timezone); explicit {
		if offset != e.Timestamp.OffsetSeconds {
			return ErrInvalidOffset
		}
	}

	if input.Timezone == "UTC" && e.Timestamp.OffsetSeconds != 0 {
		return ErrInvalidOffset
	}

	return nil
}

func (d Document) Validate() error {
	if d.SchemaVersion != SchemaVersion ||
		!idPattern.MatchString(d.IncidentID) ||
		d.Events == nil ||
		d.Audit == nil ||
		len(d.Events) > MaxEvents ||
		len(d.Audit) > MaxAuditEntries ||
		d.Revision != uint64(len(d.Audit)) {
		return ErrInvalidDocument
	}

	active := make(map[string]Event)
	seen := make(map[string]bool)

	var previous time.Time

	for i, entry := range d.Audit {
		if entry.Sequence != uint64(i+1) ||
			!idPattern.MatchString(entry.EventID) ||
			!validInvestigator(entry.Investigator) ||
			!validUTC(entry.Timestamp) ||
			(!previous.IsZero() &&
				entry.Timestamp.Before(previous)) {
			return ErrInvalidDocument
		}

		previous = entry.Timestamp

		current, exists := active[entry.EventID]

		if entry.Before != nil {
			if err := entry.Before.Validate(); err != nil {
				return err
			}
		}

		if entry.After != nil {
			if err := entry.After.Validate(); err != nil {
				return err
			}

			if entry.After.ID != entry.EventID ||
				entry.After.UpdatedBy != entry.Investigator ||
				!entry.After.UpdatedAt.Equal(entry.Timestamp) {
				return ErrInvalidDocument
			}
		}

		switch entry.Action {
		case AuditCreated:
			if seen[entry.EventID] ||
				exists ||
				entry.Before != nil ||
				entry.After == nil ||
				entry.After.Revision != 1 ||
				entry.After.CreatedBy != entry.Investigator ||
				!entry.After.CreatedAt.Equal(entry.Timestamp) {
				return ErrInvalidDocument
			}

			seen[entry.EventID] = true
			active[entry.EventID] = *entry.After

		case AuditUpdated:
			if !exists ||
				entry.Before == nil ||
				entry.After == nil ||
				!entry.Before.Equal(current) ||
				current.Revision == ^uint64(0) ||
				entry.After.Revision != current.Revision+1 ||
				entry.After.CreatedBy != current.CreatedBy ||
				!entry.After.CreatedAt.Equal(current.CreatedAt) {
				return ErrInvalidDocument
			}

			active[entry.EventID] = *entry.After

		case AuditDeleted:
			if !exists ||
				entry.Before == nil ||
				entry.After != nil ||
				!entry.Before.Equal(current) {
				return ErrInvalidDocument
			}

			delete(active, entry.EventID)

		default:
			return ErrInvalidDocument
		}

		if len(active) > MaxEvents {
			return ErrTimelineLimit
		}
	}

	if len(active) != len(d.Events) {
		return ErrInvalidDocument
	}

	for i, event := range d.Events {
		if err := event.Validate(); err != nil {
			return err
		}

		expected, exists := active[event.ID]

		if !exists || !event.Equal(expected) {
			return ErrInvalidDocument
		}

		delete(active, event.ID)

		if i > 0 {
			previous := d.Events[i-1]

			if event.Timestamp.UTC.Before(previous.Timestamp.UTC) ||
				(event.Timestamp.UTC.Equal(previous.Timestamp.UTC) &&
					event.ID <= previous.ID) {
				return ErrInvalidDocument
			}
		}
	}

	return nil
}

func Encode(document Document) ([]byte, error) {
	if err := document.Validate(); err != nil {
		return nil, err
	}

	data, err := json.Marshal(document)

	if err != nil {
		return nil, err
	}

	data = append(data, '\n')

	if len(data) > MaxDocumentSize {
		return nil, ErrTimelineLimit
	}

	return data, nil
}

func Decode(reader io.Reader) (Document, error) {
	data, err := io.ReadAll(
		io.LimitReader(reader, MaxDocumentSize+1),
	)

	if err != nil {
		return Document{}, err
	}

	if len(data) > MaxDocumentSize {
		return Document{}, ErrTimelineLimit
	}

	if err := strictjson.Validate(data); err != nil {
		return Document{}, ErrInvalidDocument
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var document Document

	if err := decoder.Decode(&document); err != nil {
		return Document{}, ErrInvalidDocument
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return Document{}, ErrInvalidDocument
	}

	if err := document.Validate(); err != nil {
		return Document{}, err
	}

	return document, nil
}

func Version(document Document) (string, error) {
	data, err := Encode(document)

	if err != nil {
		return "", err
	}

	digest := sha256.Sum256(data)

	return hex.EncodeToString(digest[:]), nil
}
