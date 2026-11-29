package incident

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestProvisionStorageDirectory(t *testing.T) {
	directory := filepath.Join(
		t.TempDir(),
		"DFIR-Timeline",
		"Incidents",
	)

	store, err := provisionStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	defer store.Close()

	info, err := os.Stat(directory)

	if err != nil {
		t.Fatal(err)
	}

	if !info.IsDir() {
		t.Error("storage directory not created")
	}

	if _, err := store.Create(testIncident(t)); err != nil {
		t.Fatal(err)
	}
}

func TestProvisionExistingStorageDirectory(t *testing.T) {
	directory := t.TempDir()

	store, err := provisionStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	defer store.Close()
}

func TestProvisionRejectsInvalidLocation(t *testing.T) {
	_, err := provisionStore("../outside")

	if !errors.Is(err, ErrInvalidStorageLocation) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestProvisionRejectsFileCollision(t *testing.T) {
	directory := filepath.Join(
		t.TempDir(),
		"blocked",
	)

	if err := os.WriteFile(
		directory,
		[]byte("synthetic file"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	store, err := provisionStore(directory)

	if store != nil {
		store.Close()
		t.Fatal("unexpected storage instance")
	}

	if err == nil {
		t.Error("file collision was accepted")
	}
}
