package incident

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()

	directory := t.TempDir()

	store, err := OpenStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})

	return store, directory
}

func TestStorageCreateIncident(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	incidentDirectory := filepath.Join(
		directory,
		name,
	)

	for _, folder := range []string{
		"evidence",
		"reports",
		"recovery",
	} {
		info, err := os.Stat(
			filepath.Join(
				incidentDirectory,
				folder,
			),
		)

		if err != nil {
			t.Fatal(err)
		}

		if !info.IsDir() {
			t.Error("expected incident subdirectory")
		}
	}

	file, err := os.Open(
		filepath.Join(
			incidentDirectory,
			"incident.json",
		),
	)

	if err != nil {
		t.Fatal(err)
	}

	defer file.Close()

	restored, err := Decode(file)

	if err != nil {
		t.Fatal(err)
	}

	if restored.ID != record.ID ||
		restored.Revision != record.Revision ||
		restored.Metadata != record.Metadata ||
		restored.Settings != record.Settings ||
		!restored.CreatedAt.Equal(record.CreatedAt) ||
		!restored.UpdatedAt.Equal(record.UpdatedAt) {
		t.Error("stored incident differs from original")
	}
}

func TestStorageRejectsExistingDirectory(t *testing.T) {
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

	original, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	record.Metadata.Description = "Unexpected replacement"

	_, err = store.Create(record)

	if !errors.Is(err, ErrIncidentDirectoryExists) {
		t.Fatalf("unexpected error: %v", err)
	}

	current, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(original, current) {
		t.Error("existing incident was modified")
	}
}

func TestStorageRejectsInvalidIncident(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	record.ID = "../outside"

	_, err := store.Create(record)

	if !errors.Is(err, ErrInvalidID) {
		t.Fatalf("unexpected error: %v", err)
	}

	entries, err := os.ReadDir(directory)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Error("invalid incident created files")
	}
}

func TestStorageRejectsMissingRoot(t *testing.T) {
	directory := filepath.Join(
		t.TempDir(),
		"missing",
	)

	store, err := OpenStore(directory)

	if store != nil {
		store.Close()
		t.Fatal("unexpected storage instance")
	}

	if !errors.Is(err, ErrStorageUnavailable) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStorageRejectsFileAsRoot(t *testing.T) {
	path := filepath.Join(
		t.TempDir(),
		"file.txt",
	)

	if err := os.WriteFile(
		path,
		[]byte("synthetic test"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	store, err := OpenStore(path)

	if store != nil {
		store.Close()
		t.Fatal("unexpected storage instance")
	}

	if !errors.Is(err, ErrInvalidStorageLocation) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStorageRejectsRelativeRoot(t *testing.T) {
	_, err := OpenStore("relative")

	if !errors.Is(err, ErrInvalidStorageLocation) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStorageClosedStoreRejectsCreation(t *testing.T) {
	store, _ := newTestStore(t)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	_, err := store.Create(testIncident(t))

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStorageConcurrentCreation(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	results := make(chan error, 2)

	for index := 0; index < 2; index++ {
		go func() {
			_, err := store.Create(record)
			results <- err
		}()
	}

	successes := 0
	conflicts := 0

	for index := 0; index < 2; index++ {
		err := <-results

		switch {
		case err == nil:
			successes++

		case errors.Is(
			err,
			ErrIncidentDirectoryExists,
		):
			conflicts++

		default:
			t.Errorf("unexpected error: %v", err)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Error("concurrent creation was not exclusive")
	}

	entries, err := os.ReadDir(directory)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 {
		t.Error("unexpected incident directory count")
	}
}

func TestIncidentDecodeRejectsInvalidJSON(t *testing.T) {
	record := testIncident(t)

	data, err := Encode(record)

	if err != nil {
		t.Fatal(err)
	}

	valid := string(data)

	cases := []struct {
		name  string
		input string
	}{
		{
			"Malformed",
			"{",
		},
		{
			"Duplicate property",
			`{"schema_version":1,` +
				`"schema_version":2}`,
		},
		{
			"Unknown property",
			strings.Replace(
				valid,
				"{",
				`{"unexpected":true,`,
				1,
			),
		},
		{
			"Trailing JSON",
			valid + "{}",
		},
		{
			"Null record",
			"null",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Decode(
				strings.NewReader(tc.input),
			)

			if err == nil {
				t.Error("invalid record accepted")
			}
		})
	}
}

func TestIncidentDecodeRejectsOversizedInput(t *testing.T) {
	_, err := Decode(
		strings.NewReader(
			strings.Repeat(
				"x",
				MaxIncidentFileSize+1,
			),
		),
	)

	if !errors.Is(err, ErrIncidentTooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestIncidentEncodeRejectsInvalidRecord(t *testing.T) {
	record := testIncident(t)

	record.Revision = 0

	_, err := Encode(record)

	if !errors.Is(err, ErrInvalidRevision) {
		t.Fatalf("unexpected error: %v", err)
	}
}
