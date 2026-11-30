package incident

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

func TestTimelineFirstSaveBackup(t *testing.T) {
	f := newTimelineFixture(t)

	f.add(
		t, f.load(t),
		syntheticEvent("First event", "10:00", "UTC"),
	)

	backup, err := os.Open(
		filepath.Join(f.directory, timelinePrevious),
	)

	if err != nil {
		t.Fatal(err)
	}

	previous, err := timeline.Decode(backup)
	backup.Close()

	if err != nil {
		t.Fatal(err)
	}

	if previous.Revision != 0 ||
		len(previous.Events) != 0 ||
		len(previous.Audit) != 0 ||
		previous.IncidentID != f.record.ID {
		t.Fatal("incorrect initial recovery baseline")
	}

	if err := os.Remove(
		filepath.Join(f.directory, timelineFilename),
	); err != nil {
		t.Fatal(err)
	}

	_, err = f.store.LoadTimelineByID(f.record.ID)

	if !errors.Is(err, ErrTimelineRecoveryRequired) {
		t.Fatal("missing first timeline was treated as empty")
	}
}

func TestTimelinePreservesResolvedDST(t *testing.T) {
	f := newTimelineFixture(t)

	input := syntheticEvent(
		"Ambiguous local timestamp",
		"01:30:00.123456789",
		"America/New_York",
	)

	input.Timestamp.Date = "2026-11-01"
	input.Timestamp.UTCOffset = "-04:00"

	current := f.add(t, f.load(t), input)
	original := current.Document.Events[0]

	if original.Timestamp.UTC.Format(
		"2006-01-02T15:04:05.999999999Z",
	) != "2026-11-01T05:30:00.123456789Z" {
		t.Fatal("incorrect original DST resolution")
	}

	input.Timestamp.UTCOffset = ""
	input.Description = "Updated description only"

	updated, err := f.store.EditEventByID(
		f.record.ID,
		current.Document.Revision,
		current.VersionToken,
		original.ID,
		original.Revision,
		input,
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	event := updated.Document.Events[0]

	if event.Timestamp != original.Timestamp {
		t.Fatal("unrelated edit changed resolved timestamp")
	}

	if event.Revision != 2 ||
		len(updated.Document.Audit) != 2 {
		t.Fatal("incorrect edit revision")
	}

	unchanged, err := f.store.EditEventByID(
		f.record.ID,
		updated.Document.Revision,
		updated.VersionToken,
		event.ID,
		event.Revision,
		input,
		f.investigator,
	)

	if err != nil {
		t.Fatal(err)
	}

	if unchanged.VersionToken != updated.VersionToken ||
		unchanged.Document.Revision != updated.Document.Revision {
		t.Fatal("unchanged event generated a new revision")
	}
}

func TestTimelineConcurrentSubmissions(t *testing.T) {
	f := newTimelineFixture(t)
	initial := f.load(t)

	start := make(chan struct{})
	results := make(chan error, 2)

	for _, title := range []string{
		"Concurrent event A",
		"Concurrent event B",
	} {
		go func(title string) {
			<-start

			_, err := f.store.AddEventByID(
				f.record.ID,
				initial.Document.Revision,
				initial.VersionToken,
				syntheticEvent(title, "10:00", "UTC"),
				f.investigator,
			)

			results <- err
		}(title)
	}

	close(start)

	accepted := 0
	conflicts := 0

	for i := 0; i < 2; i++ {
		err := <-results

		switch {
		case err == nil:
			accepted++

		case errors.Is(err, timeline.ErrTimelineConflict):
			conflicts++

		default:
			t.Fatalf("unexpected concurrent result: %v", err)
		}
	}

	if accepted != 1 || conflicts != 1 {
		t.Fatal("competing submissions were not serialized")
	}

	saved := f.load(t)

	if saved.Document.Revision != 1 ||
		len(saved.Document.Events) != 1 ||
		len(saved.Document.Audit) != 1 {
		t.Fatal("concurrent submission corrupted timeline")
	}
}

func TestTimelineRejectsTamperedAudit(t *testing.T) {
	f := newTimelineFixture(t)

	current := f.add(
		t, f.load(t),
		syntheticEvent("Original", "10:00", "UTC"),
	)

	document := current.Document

	document.Audit[0].After.Title = "Modified history"

	if _, err := timeline.Encode(document); err == nil {
		t.Fatal("inconsistent audit history was accepted")
	}
}

func TestTimelineBackupPendingBlocksAccess(t *testing.T) {
	f := newTimelineFixture(t)

	f.add(
		t, f.load(t),
		syntheticEvent("Original", "10:00", "UTC"),
	)

	path := filepath.Join(f.directory, timelineBackupPending)

	if err := os.WriteFile(
		path, []byte("interrupted backup"), 0600,
	); err != nil {
		t.Fatal(err)
	}

	_, err := f.store.LoadTimelineByID(f.record.ID)

	if !errors.Is(err, ErrTimelineRecoveryRequired) {
		t.Fatal("interrupted backup was ignored")
	}

	contents, err := os.ReadFile(path)

	if err != nil || string(contents) != "interrupted backup" {
		t.Fatal("pending backup was modified")
	}
}
