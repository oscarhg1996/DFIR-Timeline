package incident

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCatalogEmpty(t *testing.T) {
	store, _ := newTestStore(t)

	catalog, err := store.Catalog()

	if err != nil {
		t.Fatal(err)
	}

	if catalog == nil || len(catalog) != 0 {
		t.Fatal("expected an empty catalog")
	}
}

func TestCatalogAvailableIncident(t *testing.T) {
	store, _ := newTestStore(t)

	record := testIncident(t)

	if _, err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	catalog, err := store.Catalog()

	if err != nil {
		t.Fatal(err)
	}

	if len(catalog) != 1 {
		t.Fatal("expected one incident")
	}

	entry := catalog[0]

	if entry.ID != record.ID ||
		entry.State != CatalogAvailable ||
		entry.Title != record.Metadata.Title ||
		entry.Revision != record.Revision ||
		entry.UpdatedAt == nil ||
		!entry.UpdatedAt.Equal(record.UpdatedAt) {
		t.Fatal("incorrect catalog information")
	}
}

func TestCatalogIsolatesCorruptedIncident(t *testing.T) {
	store, directory := newTestStore(t)

	healthy := testIncident(t)
	damaged := testIncident(t)

	damaged.Metadata.Title = "Damaged Investigation"
	damaged.Metadata.CaseNumber = "TEST-002"

	if _, err := store.Create(healthy); err != nil {
		t.Fatal(err)
	}

	damagedName, err := store.Create(damaged)

	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(directory, damagedName, "incident.json"),
		[]byte("{invalid record"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	catalog, err := store.Catalog()

	if err != nil {
		t.Fatal(err)
	}

	if len(catalog) != 2 {
		t.Fatal("damaged incident blocked discovery")
	}

	states := make(map[string]string)

	for _, entry := range catalog {
		states[entry.ID] = entry.State
	}

	if states[healthy.ID] != CatalogAvailable ||
		states[damaged.ID] != CatalogRecoveryRequired {
		t.Fatal("incorrect investigation availability")
	}

	if _, err := store.LoadByID(healthy.ID); err != nil {
		t.Fatal("damaged record blocked healthy investigation")
	}

	_, err = store.LoadByID(damaged.ID)

	if !errors.Is(err, ErrIncidentRecoveryRequired) {
		t.Fatalf("unexpected error: %v", err)
	}

	// Strict duplicate discovery must remain fail-closed.
	if _, err := store.List(); err == nil {
		t.Fatal("strict discovery accepted corrupted data")
	}
}

func TestCatalogMissingIncidentFile(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(
		filepath.Join(directory, name, "incident.json"),
	); err != nil {
		t.Fatal(err)
	}

	catalog, err := store.Catalog()

	if err != nil {
		t.Fatal(err)
	}

	if len(catalog) != 1 ||
		catalog[0].State != CatalogRecoveryRequired {
		t.Fatal("missing incident was not identified")
	}
}

func TestCatalogIdentityConflict(t *testing.T) {
	store, directory := newTestStore(t)

	record := testIncident(t)

	if _, err := store.Create(record); err != nil {
		t.Fatal(err)
	}

	duplicateDirectory := filepath.Join(
		directory,
		"Conflicting-Investigation-"+record.ID,
	)

	if err := os.Mkdir(duplicateDirectory, 0700); err != nil {
		t.Fatal(err)
	}

	catalog, err := store.Catalog()

	if err != nil {
		t.Fatal(err)
	}

	if len(catalog) != 1 ||
		catalog[0].State != CatalogIdentityConflict {
		t.Fatal("ambiguous identity was not detected")
	}

	_, err = store.LoadByID(record.ID)

	if !errors.Is(err, ErrIncidentIdentityConflict) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCatalogLoadByID(t *testing.T) {
	store, _ := newTestStore(t)

	record := testIncident(t)

	name, err := store.Create(record)

	if err != nil {
		t.Fatal(err)
	}

	loaded, err := store.LoadByID(record.ID)

	if err != nil {
		t.Fatal(err)
	}

	expected, err := store.LoadVersioned(name)

	if err != nil {
		t.Fatal(err)
	}

	if loaded.Record.ID != record.ID ||
		loaded.VersionToken != expected.VersionToken {
		t.Fatal("incorrect UUID-based lookup")
	}
}

func TestCatalogRejectsInvalidID(t *testing.T) {
	store, _ := newTestStore(t)

	for _, identifier := range []string{
		"",
		"../outside",
		"C:\\Windows",
		"not-a-uuid",
	} {
		_, err := store.LoadByID(identifier)

		if !errors.Is(err, ErrInvalidID) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestCatalogUnknownID(t *testing.T) {
	store, _ := newTestStore(t)

	record := testIncident(t)

	_, err := store.LoadByID(record.ID)

	if !errors.Is(err, ErrIncidentNotFound) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCatalogIgnoresUnrelatedEntries(t *testing.T) {
	store, directory := newTestStore(t)

	if err := os.Mkdir(
		filepath.Join(directory, "unrelated-folder"),
		0700,
	); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(directory, "unrelated.txt"),
		[]byte("Synthetic unrelated material"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	catalog, err := store.Catalog()

	if err != nil {
		t.Fatal(err)
	}

	if len(catalog) != 0 {
		t.Fatal("unrelated entries appeared in catalog")
	}
}

func TestCatalogClosedStore(t *testing.T) {
	store, _ := newTestStore(t)

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	_, err := store.Catalog()

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = store.LoadByID("unused")

	if !errors.Is(err, ErrStoreClosed) {
		t.Fatalf("unexpected error: %v", err)
	}
}
