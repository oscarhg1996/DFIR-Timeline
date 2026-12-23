package hunt

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()

	store, err := OpenStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})

	return store
}

func TestStoreCreateAndGet(t *testing.T) {
	store := testStore(t)
	original := testHunt(t)

	if err := store.Create(original); err != nil {
		t.Fatal(err)
	}

	saved, err := store.Get(original.ID)

	if err != nil {
		t.Fatal(err)
	}

	if saved.ID != original.ID ||
		saved.Metadata.Title != original.Metadata.Title {
		t.Fatal("stored hunt does not match original")
	}
}

func TestStoreDuplicateRejected(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	if err := store.Create(record); !errors.Is(err, ErrHuntExists) {
		t.Fatalf("expected duplicate rejection, got %v", err)
	}
}

func TestStoreList(t *testing.T) {
	store := testStore(t)

	for n := 0; n < 3; n++ {
		if err := store.Create(testHunt(t)); err != nil {
			t.Fatal(err)
		}
	}

	records, err := store.List()

	if err != nil {
		t.Fatal(err)
	}

	if len(records) != 3 {
		t.Fatalf("expected 3 hunts, got %d", len(records))
	}
}

func TestStoreUpdate(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	record.Metadata.Status = StatusInProgress
	record.Assessment.Conclusion = "Initial review completed"

	updated, err := store.Update(record)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Revision != 2 ||
		updated.Metadata.Status != StatusInProgress {
		t.Fatal("unexpected updated hunt")
	}

	saved, err := store.Get(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if saved.Revision != 2 ||
		saved.Assessment.Conclusion != record.Assessment.Conclusion {
		t.Fatal("update was not persisted")
	}
}

func TestStoreRevisionConflict(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Update(record); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Update(record); !errors.Is(
		err, ErrRevisionConflict,
	) {
		t.Fatalf("expected revision conflict, got %v", err)
	}
}

func TestStoreTraversalRejected(t *testing.T) {
	store := testStore(t)

	for _, id := range []string{
		"../outside",
		`..\outside`,
		"/outside",
		".",
		"..",
	} {
		if _, err := store.Get(id); !errors.Is(
			err, ErrHuntNotFound,
		) {
			t.Fatalf("invalid identifier accepted: %q", id)
		}
	}
}

func TestStoreClosed(t *testing.T) {
	store := testStore(t)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := store.List(); !errors.Is(
		err, ErrStoreClosed,
	) {
		t.Fatal("closed store accepted operation")
	}
}

func TestStorePersistsAcrossReopen(t *testing.T) {
	directory := t.TempDir()
	record := testHunt(t)

	first, err := OpenStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	if err := first.Create(record); err != nil {
		first.Close()
		t.Fatal(err)
	}

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := OpenStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	defer second.Close()

	restored, err := second.Get(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if restored.ID != record.ID {
		t.Fatal("hunt did not survive storage reopen")
	}
}

func TestStoreDirectoryStructure(t *testing.T) {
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

	for _, name := range []string{
		"evidence",
		"reports",
		"recovery",
	} {
		info, err := os.Stat(
			filepath.Join(directory, record.ID, name),
		)

		if err != nil || !info.IsDir() {
			t.Fatalf("missing hunt directory: %s", name)
		}
	}

	if _, err := os.Stat(
		filepath.Join(directory, record.ID, "hunt.json"),
	); err != nil {
		t.Fatal(err)
	}
}

func TestStoreInvalidUpdatePreservesRecord(t *testing.T) {
	store := testStore(t)
	record := testHunt(t)

	if err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	invalid := record
	invalid.Metadata.Title = ""

	if _, err := store.Update(invalid); err == nil {
		t.Fatal("invalid update accepted")
	}

	saved, err := store.Get(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if saved.Revision != 1 ||
		saved.Metadata.Title != record.Metadata.Title {
		t.Fatal("invalid update altered stored hunt")
	}
}
