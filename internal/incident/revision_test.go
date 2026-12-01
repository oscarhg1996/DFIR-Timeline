package incident

import (
	"errors"
	"testing"
	"time"
)

func testUpdateInput(record Incident) UpdateInput {
	return UpdateInput{
		Title:           record.Metadata.Title,
		CaseNumber:      record.Metadata.CaseNumber,
		Description:     record.Metadata.Description,
		Severity:        record.Metadata.Severity,
		Status:          record.Metadata.Status,
		Disposition:     record.Metadata.Disposition,
		DisplayTimezone: record.Settings.DisplayTimezone,
	}
}

func TestRevisionUpdate(t *testing.T) {
	original := testIncident(t)

	input := testUpdateInput(original)

	input.Title = "Updated Investigation"
	input.Description = "Additional investigation findings"
	input.Severity = SeverityHigh
	input.Status = StatusInProgress
	input.Disposition = DispositionTruePositive
	input.DisplayTimezone = "America/New_York"

	timestamp := original.UpdatedAt.Add(time.Minute)

	updated, err := prepareUpdate(
		original,
		original.Revision,
		input,
		timestamp,
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Revision != original.Revision+1 {
		t.Error("revision was not incremented")
	}

	if updated.Metadata.Title != input.Title ||
		updated.Metadata.Description != input.Description ||
		updated.Metadata.Severity != input.Severity ||
		updated.Metadata.Status != input.Status ||
		updated.Metadata.Disposition != input.Disposition ||
		updated.Settings.DisplayTimezone != input.DisplayTimezone {
		t.Error("metadata was not updated correctly")
	}

	if !updated.UpdatedAt.Equal(timestamp) {
		t.Error("modification timestamp was not updated")
	}

	if updated.ID != original.ID ||
		updated.SchemaVersion != original.SchemaVersion ||
		updated.Metadata.Investigator != original.Metadata.Investigator ||
		!updated.CreatedAt.Equal(original.CreatedAt) {
		t.Error("protected incident metadata was modified")
	}

	if original.Revision != 1 ||
		original.Metadata.Title == input.Title {
		t.Error("original incident was modified")
	}
}

func TestRevisionRejectsStaleUpdate(t *testing.T) {
	record := testIncident(t)

	record.Revision = 2

	input := testUpdateInput(record)
	input.Title = "Stale Update"

	_, err := prepareUpdate(
		record,
		1,
		input,
		record.UpdatedAt.Add(time.Minute),
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("unexpected error: %v", err)
	}

	var conflict *RevisionConflictError

	if !errors.As(err, &conflict) {
		t.Fatal("structured conflict error missing")
	}

	if conflict.Expected != 1 ||
		conflict.Current != 2 {
		t.Error("incorrect revision conflict information")
	}

	if conflict.Error() != ErrRevisionConflict.Error() {
		t.Error("incorrect conflict message")
	}
}

func TestRevisionRejectsInvalidMetadata(t *testing.T) {
	record := testIncident(t)

	input := testUpdateInput(record)
	input.Title = ""

	_, err := prepareUpdate(
		record,
		record.Revision,
		input,
		record.UpdatedAt.Add(time.Minute),
	)

	if !errors.Is(err, ErrInvalidTitle) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRevisionNoChanges(t *testing.T) {
	record := testIncident(t)

	updated, err := prepareUpdate(
		record,
		record.Revision,
		testUpdateInput(record),
		record.UpdatedAt.Add(time.Minute),
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated != record {
		t.Error("unchanged incident created a new revision")
	}
}

func TestRevisionRejectsStaleNoOp(t *testing.T) {
	record := testIncident(t)

	record.Revision = 2

	_, err := prepareUpdate(
		record,
		1,
		testUpdateInput(record),
		record.UpdatedAt,
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRevisionRejectsOverflow(t *testing.T) {
	record := testIncident(t)

	record.Revision = ^uint64(0)

	input := testUpdateInput(record)
	input.Title = "New Title"

	_, err := prepareUpdate(
		record,
		record.Revision,
		input,
		record.UpdatedAt.Add(time.Minute),
	)

	if !errors.Is(err, ErrRevisionExhausted) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRevisionRejectsBackwardClock(t *testing.T) {
	record := testIncident(t)

	input := testUpdateInput(record)
	input.Title = "Updated Title"

	_, err := prepareUpdate(
		record,
		record.Revision,
		input,
		record.UpdatedAt.Add(-time.Minute),
	)

	if !errors.Is(err, ErrInvalidTimestamp) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRevisionNormalizesUTC(t *testing.T) {
	record := testIncident(t)

	input := testUpdateInput(record)
	input.Title = "Updated Title"

	local := record.UpdatedAt.Add(time.Minute).In(
		time.FixedZone("TestOffset", -5*60*60),
	)

	updated, err := prepareUpdate(
		record,
		record.Revision,
		input,
		local,
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.UpdatedAt.Location() != time.UTC ||
		!updated.UpdatedAt.Equal(local) {
		t.Error("timestamp was not normalized to UTC")
	}
}

func TestRevisionRejectsInvalidOriginal(t *testing.T) {
	record := testIncident(t)

	record.ID = "../outside"

	_, err := prepareUpdate(
		record,
		record.Revision,
		testUpdateInput(record),
		record.UpdatedAt,
	)

	if !errors.Is(err, ErrInvalidID) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRevisionRejectsUnsupportedTimestamp(t *testing.T) {
	record := testIncident(t)

	input := testUpdateInput(record)
	input.Title = "Updated Title"

	invalidTime := time.Date(
		10000, 1, 1, 0, 0, 0, 0, time.UTC,
	)

	_, err := prepareUpdate(
		record,
		record.Revision,
		input,
		invalidTime,
	)

	if !errors.Is(err, ErrInvalidTimestamp) {
		t.Fatalf("unexpected error: %v", err)
	}
}
