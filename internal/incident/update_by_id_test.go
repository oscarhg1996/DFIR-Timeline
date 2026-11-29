package incident

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func updateByIDFixture(
	t *testing.T,
) (*Store, Incident, string) {
	t.Helper()

	store, _ := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	return store, record, name
}

func editableIncidentFields(
	record Incident,
) UpdateInput {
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

func requireRecordVersion(
	t *testing.T,
	record Incident,
) string {
	t.Helper()

	token, err := RecordVersion(record)

	if err != nil {
		t.Fatal(err)
	}

	return token
}

func TestUpdateByIDSuccess(t *testing.T) {
	store, record, name := updateByIDFixture(t)

	input := editableIncidentFields(record)
	input.Description = "Updated synthetic findings"

	result, maintenance, err := store.UpdateByID(
		record.ID,
		record.Revision,
		requireRecordVersion(t, record),
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result.Record.Revision != record.Revision+1 {
		t.Fatal("incorrect revision increment")
	}

	if result.Record.Metadata.Description != input.Description {
		t.Fatal("description was not updated")
	}

	if result.Record.ID != record.ID ||
		!result.Record.CreatedAt.Equal(record.CreatedAt) ||
		result.Record.Metadata.Investigator !=
			record.Metadata.Investigator {
		t.Fatal("immutable metadata was modified")
	}

	if maintenance.Warning != "" {
		t.Fatal(maintenance.Warning)
	}

	saved, err := store.Load(name)
	if err != nil {
		t.Fatal(err)
	}

	if !sameIncidentRecord(saved, result.Record) {
		t.Fatal("persisted record differs from response")
	}

	expected := requireRecordVersion(t, saved)

	if result.VersionToken != expected {
		t.Fatal("incorrect saved version token")
	}
}

func TestUpdateByIDRejectsStaleRevision(t *testing.T) {
	store, record, _ := updateByIDFixture(t)

	input := editableIncidentFields(record)
	input.Description = "First modification"

	token := requireRecordVersion(t, record)

	_, _, err := store.UpdateByID(
		record.ID,
		record.Revision,
		token,
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	input.Description = "Stale modification"

	_, _, err = store.UpdateByID(
		record.ID,
		record.Revision,
		token,
		input,
	)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("unexpected error: %v", err)
	}

	current, err := store.LoadByID(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if current.Record.Metadata.Description !=
		"First modification" {
		t.Fatal("stale modification overwrote record")
	}
}

func TestUpdateByIDRejectsWrongVersion(t *testing.T) {
	store, record, _ := updateByIDFixture(t)

	input := editableIncidentFields(record)
	input.Description = "Unauthorized stale content"

	_, _, err := store.UpdateByID(
		record.ID,
		record.Revision,
		"incorrect-version",
		input,
	)

	if !errors.Is(err, ErrRecordVersionConflict) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateByIDRejectsInvalidIdentifier(t *testing.T) {
	store, record, _ := updateByIDFixture(t)

	_, _, err := store.UpdateByID(
		"../outside",
		record.Revision,
		requireRecordVersion(t, record),
		editableIncidentFields(record),
	)

	if !errors.Is(err, ErrInvalidID) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateByIDRejectsUnknownIdentifier(t *testing.T) {
	store, record, _ := updateByIDFixture(t)

	_, _, err := store.UpdateByID(
		"00000000-0000-4000-8000-000000000001",
		record.Revision,
		requireRecordVersion(t, record),
		editableIncidentFields(record),
	)

	if !errors.Is(err, ErrIncidentNotFound) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateByIDRejectsCorruptedRecord(t *testing.T) {
	directory := t.TempDir()

	store, err := OpenStore(directory)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = store.Close()
	})

	record := testIncident(t)

	name, err := store.Create(record)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		directory,
		name,
		"incident.json",
	)

	if err := os.WriteFile(
		path,
		[]byte("{invalid"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	_, _, err = store.UpdateByID(
		record.ID,
		record.Revision,
		requireRecordVersion(t, record),
		editableIncidentFields(record),
	)

	if !errors.Is(err, ErrIncidentRecoveryRequired) {
		t.Fatalf("unexpected error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "{invalid" {
		t.Fatal("corrupted original was overwritten")
	}
}

func TestUpdateByIDRejectsDuplicateMetadata(t *testing.T) {
	store, record, _ := updateByIDFixture(t)

	second := testIncident(t)
	second.Metadata.Title = "Different Investigation"
	second.Metadata.CaseNumber = "SECOND-001"

	if _, err := store.Create(second); err != nil {
		t.Fatal(err)
	}

	input := editableIncidentFields(second)
	input.Title = record.Metadata.Title

	_, _, err := store.UpdateByID(
		second.ID,
		second.Revision,
		requireRecordVersion(t, second),
		input,
	)

	if !errors.Is(err, ErrDuplicateIncident) {
		t.Fatalf("unexpected error: %v", err)
	}

	current, err := store.LoadByID(second.ID)
	if err != nil {
		t.Fatal(err)
	}

	if current.Record.Revision != second.Revision {
		t.Fatal("duplicate update modified the record")
	}
}

func TestUpdateByIDUnchangedSubmission(t *testing.T) {
	store, record, _ := updateByIDFixture(t)

	token := requireRecordVersion(t, record)

	result, maintenance, err := store.UpdateByID(
		record.ID,
		record.Revision,
		token,
		editableIncidentFields(record),
	)

	if err != nil {
		t.Fatal(err)
	}

	if result.Record.Revision != record.Revision ||
		result.VersionToken != token {
		t.Fatal("unchanged submission created a new version")
	}

	if !maintenance.Skipped {
		t.Fatal("unchanged submission triggered maintenance")
	}
}

func TestUpdateByIDConcurrentSubmissions(t *testing.T) {
	store, record, _ := updateByIDFixture(t)

	token := requireRecordVersion(t, record)

	start := make(chan struct{})
	results := make(chan error, 2)

	var workers sync.WaitGroup

	for _, description := range []string{
		"Concurrent modification A",
		"Concurrent modification B",
	} {
		workers.Add(1)

		go func(description string) {
			defer workers.Done()

			input := editableIncidentFields(record)
			input.Description = description

			<-start

			_, _, err := store.UpdateByID(
				record.ID,
				record.Revision,
				token,
				input,
			)

			results <- err
		}(description)
	}

	close(start)

	workers.Wait()
	close(results)

	successes := 0
	conflicts := 0

	for err := range results {
		switch {
		case err == nil:
			successes++

		case errors.Is(err, ErrRevisionConflict):
			conflicts++

		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Fatalf(
			"expected one save and one conflict; got %d and %d",
			successes,
			conflicts,
		)
	}

	current, err := store.LoadByID(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if current.Record.Revision != record.Revision+1 {
		t.Fatal("concurrent submissions created incorrect revision")
	}
}

func TestUpdateByIDClosedStore(t *testing.T) {
	store, record, _ := updateByIDFixture(t)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	_, _, err := store.UpdateByID(
		record.ID,
		record.Revision,
		requireRecordVersion(t, record),
		editableIncidentFields(record),
	)

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}
}
