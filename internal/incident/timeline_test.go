package incident

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

type timelineFixture struct {
	store            *Store
	record           Incident
	investigator     profile.Investigator
	directory        string
	storageDirectory string
}

func newTimelineFixture(t *testing.T) timelineFixture {
	t.Helper()

	directory := t.TempDir()

	store, err := OpenStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		store.Close()
	})

	investigator, err := profile.NewInvestigator(
		"Synthetic", "Investigator",
	)

	if err != nil {
		t.Fatal(err)
	}

	record, err := New(
		CreateInput{
			Title:           "Synthetic Timeline Investigation",
			CaseNumber:      "TIMELINE-001",
			DisplayTimezone: "UTC",
		},
		investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	return timelineFixture{
		store:            store,
		record:           record,
		investigator:     investigator,
		directory:        filepath.Join(directory, name),
		storageDirectory: directory,
	}
}

func syntheticEvent(
	title string,
	clock string,
	zone string,
) timeline.EventInput {
	return timeline.EventInput{
		Title: title,
		Timestamp: timeline.TimestampInput{
			Date:     "2026-11-30",
			Time:     clock,
			Timezone: zone,
		},
		EvidenceSource: "Synthetic logs",
	}
}

func (f timelineFixture) load(
	t *testing.T,
) VersionedTimeline {
	t.Helper()

	result, err := f.store.LoadTimelineByID(
		f.record.ID,
	)

	if err != nil {
		t.Fatal(err)
	}

	return result
}

func (f timelineFixture) add(
	t *testing.T,
	current VersionedTimeline,
	input timeline.EventInput,
) VersionedTimeline {
	t.Helper()

	result, err := f.store.AddEventByID(
		f.record.ID,
		current.Document.Revision,
		current.VersionToken,
		input,
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	return result
}

func TestTimelineEmptyInvestigation(t *testing.T) {
	f := newTimelineFixture(t)
	result := f.load(t)

	if result.Document.Revision != 0 ||
		len(result.Document.Events) != 0 ||
		len(result.Document.Audit) != 0 ||
		len(result.VersionToken) != 64 {
		t.Fatal("invalid empty timeline")
	}

	_, err := os.Stat(
		filepath.Join(f.directory, timelineFilename),
	)

	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal("reading an empty timeline created a file")
	}
}

func TestTimelinePersistentEventLifecycle(t *testing.T) {
	f := newTimelineFixture(t)

	metadataPath := filepath.Join(
		f.directory, "incident.json",
	)

	original, err := os.ReadFile(metadataPath)

	if err != nil {
		t.Fatal(err)
	}

	current := f.load(t)

	current = f.add(
		t, current,
		syntheticEvent("Second event", "05:15", "America/New_York"),
	)

	current = f.add(
		t, current,
		syntheticEvent("First event", "10:00", "UTC"),
	)

	if len(current.Document.Events) != 2 ||
		current.Document.Events[0].Title != "First event" ||
		current.Document.Revision != 2 {
		t.Fatal("incorrect chronological order")
	}

	first := current.Document.Events[0]

	updatedInput := syntheticEvent(
		"Corrected first event", "10:01", "UTC",
	)

	updatedInput.HiddenFromPresentation = true

	updated, err := f.store.EditEventByID(
		f.record.ID,
		current.Document.Revision,
		current.VersionToken,
		first.ID,
		first.Revision,
		updatedInput,
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	event := updated.Document.Events[0]

	if event.ID != first.ID ||
		event.Revision != 2 ||
		event.CreatedAt != first.CreatedAt ||
		!event.HiddenFromPresentation {
		t.Fatal("event identity or metadata lost")
	}

	deleted, err := f.store.DeleteEventByID(
		f.record.ID,
		updated.Document.Revision,
		updated.VersionToken,
		event.ID,
		event.Revision,
		true,
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(deleted.Document.Events) != 1 ||
		deleted.Document.Revision != 4 ||
		len(deleted.Document.Audit) != 4 {
		t.Fatal("incorrect final timeline")
	}

	audit := deleted.Document.Audit

	if audit[0].Action != timeline.AuditCreated ||
		audit[1].Action != timeline.AuditCreated ||
		audit[2].Action != timeline.AuditUpdated ||
		audit[3].Action != timeline.AuditDeleted ||
		audit[3].Before == nil ||
		audit[3].Before.ID != first.ID {
		t.Fatal("incorrect audit history")
	}

	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(f.storageDirectory)

	if err != nil {
		t.Fatal(err)
	}

	defer reopened.Close()

	persisted, err := reopened.LoadTimelineByID(
		f.record.ID,
	)

	if err != nil {
		t.Fatal(err)
	}

	if persisted.VersionToken != deleted.VersionToken {
		t.Fatal("timeline changed after reopening storage")
	}

	after, err := os.ReadFile(metadataPath)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(original, after) {
		t.Fatal("timeline modified incident metadata")
	}

	backup, err := os.Open(
		filepath.Join(f.directory, timelinePrevious),
	)

	if err != nil {
		t.Fatal(err)
	}

	defer backup.Close()

	previous, err := timeline.Decode(backup)

	if err != nil || previous.Revision != 3 {
		t.Fatal("previous timeline revision not preserved")
	}
}

func TestTimelineRejectsStaleModification(t *testing.T) {
	f := newTimelineFixture(t)

	initial := f.load(t)

	current := f.add(
		t, initial,
		syntheticEvent("Original", "10:00", "UTC"),
	)

	_, err := f.store.AddEventByID(
		f.record.ID,
		initial.Document.Revision,
		initial.VersionToken,
		syntheticEvent("Stale", "11:00", "UTC"),
		f.investigator,
	)

	if !errors.Is(err, timeline.ErrTimelineConflict) {
		t.Fatalf("unexpected stale write result: %v", err)
	}

	_, err = f.store.AddEventByID(
		f.record.ID,
		current.Document.Revision,
		initial.VersionToken,
		syntheticEvent("Invalid version", "11:00", "UTC"),
		f.investigator,
	)

	if !errors.Is(err, timeline.ErrTimelineConflict) {
		t.Fatal("incorrect content version accepted")
	}

	if f.load(t).VersionToken != current.VersionToken {
		t.Fatal("stale operation modified timeline")
	}
}

func TestTimelineDeleteRequiresConfirmation(t *testing.T) {
	f := newTimelineFixture(t)

	current := f.add(
		t, f.load(t),
		syntheticEvent("Preserve event", "10:00", "UTC"),
	)

	event := current.Document.Events[0]

	_, err := f.store.DeleteEventByID(
		f.record.ID,
		current.Document.Revision,
		current.VersionToken,
		event.ID,
		event.Revision,
		false,
		f.investigator,
	)

	if !errors.Is(err, timeline.ErrConfirmationRequired) {
		t.Fatal("unconfirmed deletion accepted")
	}

	if f.load(t).VersionToken != current.VersionToken {
		t.Fatal("unconfirmed deletion modified timeline")
	}
}

func TestTimelinePendingWriteRequiresRecovery(t *testing.T) {
	f := newTimelineFixture(t)

	current := f.add(
		t, f.load(t),
		syntheticEvent("Original", "10:00", "UTC"),
	)

	path := filepath.Join(
		f.directory, timelinePending,
	)

	if err := os.WriteFile(
		path, []byte("interrupted write"), 0600,
	); err != nil {
		t.Fatal(err)
	}

	_, err := f.store.LoadTimelineByID(f.record.ID)

	if !errors.Is(err, ErrTimelineRecoveryRequired) {
		t.Fatal("pending timeline write was ignored")
	}

	_, err = f.store.AddEventByID(
		f.record.ID,
		current.Document.Revision,
		current.VersionToken,
		syntheticEvent("New event", "11:00", "UTC"),
		f.investigator,
	)

	if !errors.Is(err, ErrTimelineRecoveryRequired) {
		t.Fatal("mutation accepted during recovery")
	}

	data, err := os.ReadFile(path)

	if err != nil || string(data) != "interrupted write" {
		t.Fatal("pending recovery data was modified")
	}
}

func TestTimelineCorruptRecordRequiresRecovery(t *testing.T) {
	f := newTimelineFixture(t)

	f.add(
		t, f.load(t),
		syntheticEvent("Original", "10:00", "UTC"),
	)

	path := filepath.Join(
		f.directory, timelineFilename,
	)

	if err := os.WriteFile(
		path, []byte("{invalid"), 0600,
	); err != nil {
		t.Fatal(err)
	}

	_, err := f.store.LoadTimelineByID(f.record.ID)

	if !errors.Is(err, ErrTimelineRecoveryRequired) {
		t.Fatal("corrupt timeline was accepted")
	}
}

func TestTimelineMissingCurrentWithBackup(t *testing.T) {
	f := newTimelineFixture(t)

	current := f.add(
		t, f.load(t),
		syntheticEvent("First", "10:00", "UTC"),
	)

	f.add(
		t, current,
		syntheticEvent("Second", "11:00", "UTC"),
	)

	if err := os.Remove(
		filepath.Join(f.directory, timelineFilename),
	); err != nil {
		t.Fatal(err)
	}

	_, err := f.store.LoadTimelineByID(f.record.ID)

	if !errors.Is(err, ErrTimelineRecoveryRequired) {
		t.Fatal("missing timeline silently treated as empty")
	}
}

func TestTimelineRejectsInvalidIncidentIdentifier(t *testing.T) {
	f := newTimelineFixture(t)

	if _, err := f.store.LoadTimelineByID(
		"../outside",
	); err == nil {
		t.Fatal("invalid investigation identifier accepted")
	}
}
