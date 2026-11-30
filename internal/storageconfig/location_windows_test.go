package storageconfig

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLocationAcceptsExistingDirectory(t *testing.T) {
	directory := t.TempDir()

	if err := ValidateLocation(directory); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(directory)

	if err != nil || len(entries) != 0 {
		t.Fatal("validation left unexpected files")
	}
}

func TestLocationPreservesExistingFiles(t *testing.T) {
	directory := t.TempDir()

	path := filepath.Join(directory, "existing.txt")

	original := []byte("existing investigator data")

	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}

	if err := ValidateLocation(directory); err != nil {
		t.Fatal(err)
	}

	after, err := os.ReadFile(path)

	if err != nil || string(after) != string(original) {
		t.Fatal("existing data was modified")
	}

	entries, err := os.ReadDir(directory)

	if err != nil || len(entries) != 1 {
		t.Fatal("unexpected files remain")
	}
}

func TestLocationRejectsInvalidPaths(t *testing.T) {
	directory := t.TempDir()

	volume := filepath.VolumeName(directory)

	cases := map[string]string{
		"empty":              "",
		"relative":           "Incidents",
		"drive root":         volume + `\`,
		"network share":      `\\invalid-host\share\Incidents`,
		"device namespace":   `\\.\C:\Incidents`,
		"extended namespace": `\\?\C:\Incidents`,
		"missing directory":  filepath.Join(directory, "missing"),
		"alternate stream":   directory + ":stream",
		"reserved device":    filepath.Join(directory, "NUL"),
		"trailing dot":       directory + ".",
		"trailing space":     directory + " ",
	}

	for name, location := range cases {
		t.Run(name, func(t *testing.T) {
			if err := ValidateLocation(location); !errors.Is(
				err, ErrInvalidLocation,
			) {
				t.Fatalf("invalid location accepted: %v", err)
			}
		})
	}
}

func TestLocationRejectsRegularFile(t *testing.T) {
	directory := t.TempDir()

	path := filepath.Join(directory, "not-a-directory.txt")

	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := ValidateLocation(path); err == nil {
		t.Fatal("regular file accepted")
	}
}

func TestLocationRejectsIndividualInvestigation(t *testing.T) {
	directory := t.TempDir()

	path := filepath.Join(directory, "incident.json")

	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := ValidateLocation(directory); err == nil {
		t.Fatal("individual investigation accepted as storage")
	}

	data, err := os.ReadFile(path)

	if err != nil || string(data) != "{}" {
		t.Fatal("investigation record was modified")
	}
}
