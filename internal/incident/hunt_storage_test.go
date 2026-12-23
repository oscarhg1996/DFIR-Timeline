package incident

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
)

func TestHuntStorageIsolation(t *testing.T) {
	store, directory := newTestStore(t)

	investigation := testIncident(t)

	if _, err := store.Create(investigation); err != nil {
		t.Fatal(err)
	}

	hunts, err := store.OpenHuntStore()

	if err != nil {
		t.Fatal(err)
	}

	defer hunts.Close()

	record, err := hunt.New(hunt.CreateInput{
		Title:        "Synthetic threat hunt",
		Investigator: "Test Analyst",
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := hunts.Create(record); err != nil {
		t.Fatal(err)
	}

	incidents, err := store.List()

	if err != nil {
		t.Fatal(err)
	}

	if len(incidents) != 1 ||
		incidents[0].Record.ID != investigation.ID {
		t.Fatal("hunt storage affected incident discovery")
	}

	catalog, err := store.Catalog()

	if err != nil {
		t.Fatal(err)
	}

	if len(catalog) != 1 {
		t.Fatal("hunt storage affected incident catalog")
	}

	huntRecords, err := hunts.List()

	if err != nil {
		t.Fatal(err)
	}

	if len(huntRecords) != 1 ||
		huntRecords[0].ID != record.ID {
		t.Fatal("incident storage affected hunt discovery")
	}

	expectedPath := filepath.Join(
		directory,
		hunt.StorageDirectoryName,
		record.ID,
		"hunt.json",
	)

	if _, err := os.Stat(expectedPath); err != nil {
		t.Fatal(err)
	}
}

func TestHuntStorageReopen(t *testing.T) {
	store, _ := newTestStore(t)

	first, err := store.OpenHuntStore()

	if err != nil {
		t.Fatal(err)
	}

	record, err := hunt.New(hunt.CreateInput{
		Title: "Persistent hunt",
	})

	if err != nil {
		first.Close()
		t.Fatal(err)
	}

	if err := first.Create(record); err != nil {
		first.Close()
		t.Fatal(err)
	}

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := store.OpenHuntStore()

	if err != nil {
		t.Fatal(err)
	}

	defer second.Close()

	restored, err := second.Get(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	if restored.ID != record.ID {
		t.Fatal("hunt was not preserved")
	}
}

func TestHuntStorageRejectsExistingFile(t *testing.T) {
	store, directory := newTestStore(t)

	path := filepath.Join(
		directory,
		hunt.StorageDirectoryName,
	)

	if err := os.WriteFile(
		path, []byte("existing file"), 0600,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := store.OpenHuntStore(); !errors.Is(
		err, hunt.ErrInvalidStorage,
	) {
		t.Fatalf("unexpected error: %v", err)
	}

	content, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if string(content) != "existing file" {
		t.Fatal("existing file was modified")
	}
}

func TestHuntStorageRejectsClosedParent(t *testing.T) {
	store, _ := newTestStore(t)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := store.OpenHuntStore(); !errors.Is(
		err, ErrStoreClosed,
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestHuntStorageRejectsSymlink(t *testing.T) {
	store, directory := newTestStore(t)

	outside := t.TempDir()

	err := os.Symlink(
		outside,
		filepath.Join(
			directory,
			hunt.StorageDirectoryName,
		),
	)

	if err != nil {
		t.Skip("symbolic link creation unavailable")
	}

	if _, err := store.OpenHuntStore(); !errors.Is(
		err, hunt.ErrInvalidStorage,
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}
