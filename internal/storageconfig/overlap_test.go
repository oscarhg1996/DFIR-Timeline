package storageconfig

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStorageSeparation(t *testing.T) {
	base := t.TempDir()

	config := filepath.Join(base, "Config")
	defaultRoot := filepath.Join(base, "Default", "Incidents")
	currentRoot := filepath.Join(base, "Custom", "Incidents")

	cases := []struct {
		name      string
		candidate string
		allowed   bool
	}{
		{
			"independent location",
			filepath.Join(base, "Other"),
			true,
		},
		{
			"configuration directory",
			config,
			false,
		},
		{
			"inside configuration",
			filepath.Join(config, "Cases"),
			false,
		},
		{
			"parent of configuration",
			base,
			false,
		},
		{
			"exact default location",
			defaultRoot,
			true,
		},
		{
			"inside default storage",
			filepath.Join(defaultRoot, "Nested"),
			false,
		},
		{
			"parent of default storage",
			filepath.Dir(defaultRoot),
			false,
		},
		{
			"exact current location",
			currentRoot,
			true,
		},
		{
			"inside current storage",
			filepath.Join(currentRoot, "Nested"),
			false,
		},
		{
			"parent of current storage",
			filepath.Dir(currentRoot),
			false,
		},
		{
			"similar directory prefix",
			currentRoot + "-Archive",
			true,
		},
		{
			"similar configuration prefix",
			config + "-Archive",
			true,
		},
		{
			"relative path",
			"Incidents",
			false,
		},
		{
			"empty path",
			"",
			false,
		},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			err := ValidateSeparation(
				item.candidate,
				config,
				defaultRoot,
				currentRoot,
			)

			if item.allowed {
				if err != nil {
					t.Fatalf("valid separation rejected: %v", err)
				}
			} else if !errors.Is(err, ErrInvalidLocation) {
				t.Fatalf("unsafe separation accepted: %v", err)
			}
		})
	}
}

func TestStorageSeparationWithoutCurrentLocation(t *testing.T) {
	base := t.TempDir()

	err := ValidateSeparation(
		filepath.Join(base, "Custom"),
		filepath.Join(base, "Config"),
		filepath.Join(base, "Default"),
		"",
	)

	if err != nil {
		t.Fatal(err)
	}
}

func TestStorageSeparationWindowsCaseInsensitivity(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-specific path comparison")
	}

	base := t.TempDir()

	config := filepath.Join(base, "Config")
	defaultRoot := filepath.Join(base, "Default")
	currentRoot := filepath.Join(base, "Custom")

	if err := ValidateSeparation(
		strings.ToUpper(config),
		config,
		defaultRoot,
		currentRoot,
	); !errors.Is(err, ErrInvalidLocation) {
		t.Fatal("configuration alias accepted")
	}

	if err := ValidateSeparation(
		strings.ToUpper(currentRoot),
		config,
		defaultRoot,
		currentRoot,
	); err != nil {
		t.Fatal("same storage location rejected")
	}

	if err := ValidateSeparation(
		filepath.Join(strings.ToUpper(currentRoot), "Nested"),
		config,
		defaultRoot,
		currentRoot,
	); !errors.Is(err, ErrInvalidLocation) {
		t.Fatal("nested storage alias accepted")
	}
}
