package incident

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStorageUpdateIncident(t *testing.T) {
	store, directory := newTestStore(t)

	original := testIncident(t)

	name, err := store.Create(original)

	if err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(original)
	input.Title = "Updated Investigation"
	input.Description = "Additional investigation details"

	updated, err := store.Update(
		name,
		original.Revision,
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Revision != 2 {
		t.Error("incorrect updated revision")
	}

	restored, err := store.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	if restored.Revision != updated.Revision ||
		restored.Metadata != updated.Metadata ||
		restored.ID != original.ID {
		t.Error("updated incident was not persisted")
	}

	backupPath := filepath.Join(
		directory,
		name,
		"recovery",
		recoveryFilename(1),
	)

	data, err := os.ReadFile(backupPath)

	if err != nil {
		t.Fatal(err)
	}

	backup, err := Decode(bytes.NewReader(data))

	if err != nil {
		t.Fatal(err)
	}

	if backup.Revision != 1 ||
		backup.Metadata != original.Metadata ||
		backup.ID != original.ID {
		t.Error("incorrect recovery snapshot")
	}
}

func TestStorageUpdateRejectsStaleRevision(t *testing.T) {
	store, _ := newTestStore(t)

	original := testIncident(t)

	name, err := store.Create(original)

	if err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(original)
	input.Title = "First Update"

	if _, err := store.Update(name, 1, input); err != nil {
		t.Fatal(err)
	}

	input.Title = "Stale Update"

	_, err = store.Update(name, 1, input)

	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("unexpected error: %v", err)
	}

	restored, err := store.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	if restored.Revision != 2 ||
		restored.Metadata.Title != "First Update" {
		t.Error("stale request overwrote incident")
	}
}

func TestStorageUpdatePreservesMultipleRevisions(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(record)

	input.Title = "Second Revision"

	second, err := store.Update(name, 1, input)

	if err != nil {
		t.Fatal(err)
	}

	input.Title = "Third Revision"

	third, err := store.Update(
		name,
		second.Revision,
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	if third.Revision != 3 {
		t.Error("incorrect revision")
	}

	entries, err := os.ReadDir(
		filepath.Join(directory, name, "recovery"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 2 {
		t.Error("incorrect recovery snapshot count")
	}

	for _, revision := range []uint64{1, 2} {
		path := filepath.Join(
			directory,
			name,
			"recovery",
			recoveryFilename(revision),
		)

		data, err := os.ReadFile(path)

		if err != nil {
			t.Fatal(err)
		}

		backup, err := Decode(bytes.NewReader(data))

		if err != nil {
			t.Fatal(err)
		}

		if backup.Revision != revision {
			t.Error("incorrect stored recovery revision")
		}
	}
}

func TestStorageUpdateNoChanges(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	updated, err := store.Update(
		name,
		1,
		testUpdateInput(record),
	)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Revision != 1 {
		t.Error("unchanged record created revision")
	}

	entries, err := os.ReadDir(
		filepath.Join(directory, name, "recovery"),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Error("unchanged record created recovery files")
	}
}

func TestStorageUpdateRejectsInvalidInput(t *testing.T) {
	store, directory := newTestStore(t)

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

	before, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(record)
	input.Title = ""

	_, err = store.Update(name, 1, input)

	if !errors.Is(err, ErrInvalidTitle) {
		t.Fatalf("unexpected error: %v", err)
	}

	after, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) {
		t.Error("invalid request changed incident file")
	}
}

func TestStorageUpdateRejectsCorruptRecovery(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		directory,
		name,
		"recovery",
		recoveryFilename(1),
	)

	if err := os.WriteFile(
		path,
		[]byte("{invalid"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(record)
	input.Title = "New Title"

	_, err = store.Update(name, 1, input)

	if !errors.Is(err, ErrRecoveryConflict) {
		t.Fatalf("unexpected error: %v", err)
	}

	restored, err := store.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	if restored.Revision != 1 ||
		restored.Metadata != record.Metadata {
		t.Error("failed recovery validation changed incident")
	}
}

func TestStorageUpdateReusesValidRecovery(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	data, err := Encode(record)

	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(
		directory,
		name,
		"recovery",
		recoveryFilename(1),
	)

	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	input := testUpdateInput(record)
	input.Title = "Retried Update"

	updated, err := store.Update(name, 1, input)

	if err != nil {
		t.Fatal(err)
	}

	if updated.Revision != 2 {
		t.Error("valid recovery retry failed")
	}

	after, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(data, after) {
		t.Error("existing recovery snapshot was overwritten")
	}
}

func TestStorageUpdateConcurrentRequests(t *testing.T) {
	store, _ := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	results := make(chan error, 2)

	for _, title := range []string{
		"First Concurrent Update",
		"Second Concurrent Update",
	} {
		go func(title string) {
			input := testUpdateInput(record)
			input.Title = title

			_, err := store.Update(name, 1, input)

			results <- err
		}(title)
	}

	successes := 0
	conflicts := 0

	for index := 0; index < 2; index++ {
		err := <-results

		switch {
		case err == nil:
			successes++

		case errors.Is(err, ErrRevisionConflict):
			conflicts++

		default:
			t.Errorf("unexpected error: %v", err)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Error("concurrent revision enforcement failed")
	}

	restored, err := store.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	if restored.Revision != 2 {
		t.Error("incorrect final revision")
	}
}

func TestStorageUpdateClosedStore(t *testing.T) {
	store, _ := newTestStore(t)

	record := testIncident(t)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	_, err := store.Update(
		"unused",
		1,
		testUpdateInput(record),
	)

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStorageUpdateRejectsTraversal(t *testing.T) {
	store, _ := newTestStore(t)

	record := testIncident(t)

	_, err := store.Update(
		"../outside",
		1,
		testUpdateInput(record),
	)

	if !errors.Is(err, ErrInvalidIncidentDirectory) {
		t.Fatalf("unexpected error: %v", err)
	}
}
