package hunt

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHuntMutationCommitGuard(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	record := testHunt(t)

	denied := errors.New("authorization expired")

	guard := EvidenceCommitGuard(
		func(commit func() error) error {
			return denied
		},
	)

	if err := store.Create(record, guard); !errors.Is(err, denied) {
		t.Fatalf("creation guard failed: %v", err)
	}

	if _, err := store.Get(record.ID); !errors.Is(err, ErrHuntNotFound) {
		t.Fatal("rejected creation persisted")
	}

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	originalTitle := record.Metadata.Title
	record.Metadata.Title = "Unauthorized modification"

	if _, err := store.Update(
		record, guard,
	); !errors.Is(err, denied) {
		t.Fatalf("update guard failed: %v", err)
	}

	if _, err := store.AddActivity(
		record.ID,
		record.Revision,
		ActivityInput{
			Title:    "Unauthorized activity",
			Category: "Network",
		},
		guard,
	); !errors.Is(err, denied) {
		t.Fatalf("activity guard failed: %v", err)
	}

	saved, err := store.Get(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if saved.Revision != record.Revision ||
		saved.Metadata.Title != originalTitle ||
		len(saved.Activities) != len(record.Activities) {
		t.Fatal("rejected mutation changed the hunt")
	}

	audit, err := store.ListAudit(record.ID)

	if err != nil || len(audit) != 1 {
		t.Fatal("rejected mutation changed the audit history")
	}
}

func TestHuntEvidenceQuota(t *testing.T) {
	directory := t.TempDir()

	path := filepath.Join(directory, "retained.bin")

	if err := os.WriteFile(
		path, make([]byte, 1024), 0600,
	); err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(directory)

	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	if err := checkEvidenceQuota(
		root, MaxHuntEvidenceBytes-1024,
	); err != nil {
		t.Fatalf("exact quota rejected: %v", err)
	}

	if err := checkEvidenceQuota(
		root, MaxHuntEvidenceBytes-1023,
	); !errors.Is(err, ErrEvidenceQuota) {
		t.Fatalf("quota exceeded but accepted: %v", err)
	}

	if err := checkEvidenceQuota(
		root, -1,
	); !errors.Is(err, ErrEvidenceQuota) {
		t.Fatal("negative size accepted")
	}
}

func TestHuntInterruptedSaveDetection(t *testing.T) {
	directory := t.TempDir()

	store, err := OpenStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	count, err := store.PendingSaveCount(record.ID)

	if err != nil || count != 0 {
		t.Fatal("unexpected pending save")
	}

	identifier, err := generateID()
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		directory,
		record.ID,
		".pending-"+identifier+".json",
	)

	if err := os.WriteFile(
		path, []byte("synthetic interrupted save"), 0600,
	); err != nil {
		t.Fatal(err)
	}

	count, err = store.PendingSaveCount(record.ID)

	if err != nil || count != 1 {
		t.Fatal("interrupted save was not detected")
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatal("interrupted save was not preserved")
	}
}
