package storageconfig

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPhysicalStorageSeparation(t *testing.T) {
	base := t.TempDir()

	config := filepath.Join(base, "Config")
	defaultRoot := filepath.Join(base, "Default")
	currentRoot := filepath.Join(base, "Custom")
	independent := filepath.Join(base, "Independent")
	nested := filepath.Join(currentRoot, "Nested")

	for _, directory := range []string{
		config,
		defaultRoot,
		currentRoot,
		independent,
		nested,
	} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		name      string
		candidate string
		allowed   bool
	}{
		{"independent", independent, true},
		{"configuration", config, false},
		{"default", defaultRoot, true},
		{"current", currentRoot, true},
		{"nested", nested, false},
		{"parent", base, false},
		{
			"missing",
			filepath.Join(base, "Missing"),
			false,
		},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			err := ValidatePhysicalSeparation(
				item.candidate,
				config,
				defaultRoot,
				currentRoot,
			)

			if item.allowed {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, ErrInvalidLocation) {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}

func TestPhysicalSeparationWithMissingDefault(t *testing.T) {
	base := t.TempDir()

	config := filepath.Join(base, "Config")
	candidate := filepath.Join(base, "Custom")

	for _, directory := range []string{
		config,
		candidate,
	} {
		if err := os.Mkdir(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}

	err := ValidatePhysicalSeparation(
		candidate,
		config,
		filepath.Join(base, "MissingDefault"),
		"",
	)

	if err != nil {
		t.Fatal(err)
	}
}

func TestPhysicalSeparationRejectsRegularFile(t *testing.T) {
	base := t.TempDir()

	candidate := filepath.Join(base, "File.txt")

	if err := os.WriteFile(
		candidate,
		[]byte("test"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	err := ValidatePhysicalSeparation(
		candidate,
		filepath.Join(base, "Config"),
		filepath.Join(base, "Default"),
		"",
	)

	if !errors.Is(err, ErrInvalidLocation) {
		t.Fatal("regular file accepted")
	}
}

func TestMatchesFilesystemIdentity(t *testing.T) {
	directory := t.TempDir()
	other := t.TempDir()

	first, err := os.Stat(directory)

	if err != nil {
		t.Fatal(err)
	}

	second, err := os.Stat(directory)

	if err != nil {
		t.Fatal(err)
	}

	unrelated, err := os.Stat(other)

	if err != nil {
		t.Fatal(err)
	}

	if !matchesIdentity(first, []os.FileInfo{second}) {
		t.Fatal("matching filesystem identity not recognized")
	}

	if matchesIdentity(first, []os.FileInfo{unrelated}) {
		t.Fatal("unrelated filesystem identity matched")
	}
}
