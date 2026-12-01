package tagbank

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()

	directory := t.TempDir()

	store, err := NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	return store, directory
}

func TestTagBankDefaults(t *testing.T) {
	store, directory := newTestStore(t)

	values, err := store.List()

	if err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(values, "Phishing") {
		t.Fatal("default tags unavailable")
	}

	entries, err := os.ReadDir(directory)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Fatal("reading defaults created files")
	}

	values[0] = "Modified"

	if Defaults()[0] == "Modified" {
		t.Fatal("default tags share mutable storage")
	}
}

func TestTagBankPersistence(t *testing.T) {
	store, directory := newTestStore(t)

	for _, value := range []string{
		"Custom Investigation",
		"Custom Detection",
		"Investigación",
	} {
		canonical, created, err := store.Add(value)

		if err != nil || !created || canonical != value {
			t.Fatalf("tag creation failed: %v", err)
		}
	}

	reopened, err := NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	values, err := reopened.List()

	if err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{
		"Custom Investigation",
		"Custom Detection",
		"Investigación",
		"Phishing",
	} {
		if !slices.Contains(values, expected) {
			t.Fatalf("tag missing after reload: %q", expected)
		}
	}
}

func TestTagBankDuplicateProtection(t *testing.T) {
	store, directory := newTestStore(t)

	canonical, created, err := store.Add("phishing")

	if err != nil || created || canonical != "Phishing" {
		t.Fatal("default tag duplication accepted")
	}

	if _, err := os.Stat(filepath.Join(directory, filename)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("default duplicate created tag bank")
	}

	if _, created, err := store.Add("Custom Tag"); err != nil || !created {
		t.Fatal("custom tag creation failed")
	}

	canonical, created, err = store.Add("CUSTOM TAG")

	if err != nil || created || canonical != "Custom Tag" {
		t.Fatal("custom tag duplication accepted")
	}

	values, err := store.List()

	if err != nil || len(values) != len(Defaults())+1 {
		t.Fatal("duplicate altered bank")
	}
}

func TestTagBankInvalidInput(t *testing.T) {
	store, directory := newTestStore(t)

	for _, value := range []string{
		"", " Tag", "Tag ", "line\nbreak", "hidden\u202e",
	} {
		_, _, err := store.Add(value)

		if !errors.Is(err, timeline.ErrInvalidTag) {
			t.Errorf("invalid tag accepted: %q", value)
		}
	}

	entries, err := os.ReadDir(directory)

	if err != nil || len(entries) != 0 {
		t.Fatal("invalid input modified storage")
	}
}

func TestTagBankCorruptionPreserved(t *testing.T) {
	cases := []string{
		`invalid JSON`,
		`{"schema_version":2,"custom_tags":[]}`,
		`{"schema_version":1,"custom_tags":null}`,
		`{"schema_version":1,"custom_tags":["Phishing"]}`,
		`{"schema_version":1,"custom_tags":["Test","test"]}`,
		`{"schema_version":1,"custom_tags":[],"extra":true}`,
		`{"schema_version":1,"CUSTOM_TAGS":[]}`,
		`{"schema_version":1,"custom_tags":[],"custom_tags":[]}`,
	}

	for _, value := range cases {
		store, directory := newTestStore(t)
		path := filepath.Join(directory, filename)

		original := []byte(value)

		if err := os.WriteFile(path, original, 0600); err != nil {
			t.Fatal(err)
		}

		if _, err := store.List(); !errors.Is(err, ErrInvalidBank) {
			t.Fatal("corrupted bank was accepted")
		}

		if _, _, err := store.Add("New Tag"); !errors.Is(err, ErrInvalidBank) {
			t.Fatal("corrupted bank was overwritten")
		}

		actual, err := os.ReadFile(path)

		if err != nil || !bytes.Equal(original, actual) {
			t.Fatal("corrupted bank was modified")
		}
	}
}

func TestTagBankConcurrentCreation(t *testing.T) {
	store, _ := newTestStore(t)

	var group sync.WaitGroup

	for _, value := range []string{
		"Custom A", "Custom B", "Custom C",
		"CUSTOM A", "custom b", "Custom D",
	} {
		group.Add(1)

		go func(value string) {
			defer group.Done()

			if _, _, err := store.Add(value); err != nil {
				t.Errorf("concurrent tag creation failed: %v", err)
			}
		}(value)
	}

	group.Wait()

	values, err := store.List()

	if err != nil {
		t.Fatal(err)
	}

	if len(values) != len(Defaults())+4 {
		t.Fatal("concurrent creation lost or duplicated tags")
	}
}

func TestTagBankCapacity(t *testing.T) {
	bank := emptyBank()

	for i := 0; i <= MaxCustomTags; i++ {
		bank.CustomTags = append(bank.CustomTags, "Tag")
	}

	if !errors.Is(validate(bank), ErrInvalidBank) {
		t.Fatal("oversized tag bank accepted")
	}
}
