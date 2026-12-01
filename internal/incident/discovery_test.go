package incident

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStorageDiscoverIncidents(t *testing.T) {
	store, directory := newTestStore(t)

	first := testIncident(t)
	second := testIncident(t)

	second.Metadata.Title = "Second Investigation"
	second.Metadata.CaseNumber = "TEST-002"

	firstName, err := store.Create(first)

	if err != nil {
		t.Fatal(err)
	}

	_, err = store.Create(second)

	if err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(
		filepath.Join(directory, "unrelated-folder"),
		0700,
	); err != nil {
		t.Fatal(err)
	}

	records, err := store.List()

	if err != nil {
		t.Fatal(err)
	}

	if len(records) != 2 {
		t.Fatalf(
			"expected two incidents, received %d",
			len(records),
		)
	}

	restored, err := store.Load(firstName)

	if err != nil {
		t.Fatal(err)
	}

	if restored.ID != first.ID ||
		restored.Metadata != first.Metadata {
		t.Error("loaded incident differs from original")
	}
}

func TestStorageReopenAfterClose(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	defer reopened.Close()

	restored, err := reopened.Load(name)

	if err != nil {
		t.Fatal(err)
	}

	if restored.ID != record.ID {
		t.Error("incident did not persist")
	}
}

func TestStorageDuplicateWarning(t *testing.T) {
	store, directory := newTestStore(t)

	first := testIncident(t)
	second := testIncident(t)

	if _, err := store.Create(first); err != nil {
		t.Fatal(err)
	}

	_, err := store.Create(second)

	var duplicate *DuplicateError

	if !errors.As(err, &duplicate) {
		t.Fatalf("expected duplicate error, received %v", err)
	}

	if len(duplicate.Matches) != 1 {
		t.Fatal("expected one duplicate match")
	}

	if !duplicate.Matches[0].TitleMatches ||
		!duplicate.Matches[0].CaseNumberMatches {
		t.Error("incorrect duplicate information")
	}

	if duplicate.SuggestedTitle != SuggestDatedTitle(
		second.Metadata.Title,
		second.CreatedAt,
	) {
		t.Error("incorrect suggested title")
	}

	entries, err := os.ReadDir(directory)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 {
		t.Error("duplicate warning created a directory")
	}
}

func TestStorageAcceptsDatedTitle(t *testing.T) {
	store, _ := newTestStore(t)

	first := testIncident(t)
	second := testIncident(t)

	second.Metadata.CaseNumber = "TEST-002"

	if _, err := store.Create(first); err != nil {
		t.Fatal(err)
	}

	_, err := store.Create(second)

	var duplicate *DuplicateError

	if !errors.As(err, &duplicate) {
		t.Fatalf("unexpected error: %v", err)
	}

	second.Metadata.Title = duplicate.SuggestedTitle

	if _, err := store.Create(second); err != nil {
		t.Fatal(err)
	}

	records, err := store.List()

	if err != nil {
		t.Fatal(err)
	}

	if len(records) != 2 {
		t.Error("dated incident was not created")
	}
}

func TestStorageExplicitDuplicateApproval(t *testing.T) {
	store, _ := newTestStore(t)

	first := testIncident(t)
	second := testIncident(t)

	if _, err := store.Create(first); err != nil {
		t.Fatal(err)
	}

	if _, err := store.CreateSeparate(second); err != nil {
		t.Fatal(err)
	}

	records, err := store.List()

	if err != nil {
		t.Fatal(err)
	}

	if len(records) != 2 {
		t.Error("explicitly approved incident not created")
	}
}

func TestStorageRejectsDuplicateIdentifier(t *testing.T) {
	store, _ := newTestStore(t)

	first := testIncident(t)

	if _, err := store.Create(first); err != nil {
		t.Fatal(err)
	}

	second := first

	second.Metadata.Title = "Changed Incident Title"

	_, err := store.CreateSeparate(second)

	if !errors.Is(err, ErrDuplicateIncidentID) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStorageRejectsTraversal(t *testing.T) {
	store, _ := newTestStore(t)

	_, err := store.Load("../outside")

	if !errors.Is(err, ErrInvalidIncidentDirectory) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStorageClosedDiscovery(t *testing.T) {
	store, _ := newTestStore(t)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	_, err := store.List()

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = store.Load("anything")

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStorageDetectsCorruptIncident(t *testing.T) {
	store, directory := newTestStore(t)

	name, err := store.Create(testIncident(t))

	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(directory, name, "incident.json"),
		[]byte("{invalid"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	_, err = store.List()

	if !errors.Is(err, ErrIncidentDiscoveryFailed) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStorageConcurrentDuplicateDetection(t *testing.T) {
	store, _ := newTestStore(t)

	first := testIncident(t)
	second := testIncident(t)

	results := make(chan error, 2)

	for _, record := range []Incident{first, second} {
		go func(record Incident) {
			_, err := store.Create(record)
			results <- err
		}(record)
	}

	successes := 0
	duplicates := 0

	for index := 0; index < 2; index++ {
		err := <-results

		switch {
		case err == nil:
			successes++

		case errors.Is(err, ErrDuplicateIncident):
			duplicates++

		default:
			t.Errorf("unexpected error: %v", err)
		}
	}

	if successes != 1 || duplicates != 1 {
		t.Error("concurrent duplicate detection failed")
	}
}
