package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/storageconfig"
)

func TestSelectedStorageUsesDefault(t *testing.T) {
	expected := errors.New("test default initializer")
	called := false

	_, err := openSelectedIncidentStore(
		storageconfig.Default(),
		t.TempDir(),
		func() (string, error) {
			t.Fatal("unexpected custom storage validation")
			return "", nil
		},
		func() (*incident.Store, error) {
			called = true
			return nil, expected
		},
	)

	if !called || !errors.Is(err, expected) {
		t.Fatal("default initializer was not used correctly")
	}
}

func TestSelectedStorageOpensCustomDirectory(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows custom storage validation")
	}

	base := t.TempDir()

	configDirectory := filepath.Join(base, "Config")
	defaultDirectory := filepath.Join(base, "Default")
	customDirectory := filepath.Join(base, "Custom")

	for _, directory := range []string{
		configDirectory,
		defaultDirectory,
		customDirectory,
	} {
		if err := os.Mkdir(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}

	config := storageconfig.Config{
		SchemaVersion: storageconfig.SchemaVersion,
		Mode:          storageconfig.ModeCustom,
		Directory:     customDirectory,
	}

	store, err := openSelectedIncidentStore(
		config,
		configDirectory,
		func() (string, error) {
			return defaultDirectory, nil
		},
		func() (*incident.Store, error) {
			t.Fatal("custom storage fell back to default")
			return nil, nil
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if store == nil {
		t.Fatal("custom storage did not open")
	}

	defer store.Close()

	entries, err := os.ReadDir(customDirectory)

	if err != nil || len(entries) != 0 {
		t.Fatal("unexpected custom directory contents")
	}
}

func TestSelectedStorageRejectsMissingCustomDirectory(
	t *testing.T,
) {
	base := t.TempDir()

	missing := filepath.Join(base, "Missing")

	config := storageconfig.Config{
		SchemaVersion: storageconfig.SchemaVersion,
		Mode:          storageconfig.ModeCustom,
		Directory:     missing,
	}

	store, err := openSelectedIncidentStore(
		config,
		filepath.Join(base, "Config"),
		func() (string, error) {
			return filepath.Join(base, "Default"), nil
		},
		func() (*incident.Store, error) {
			t.Fatal("missing custom storage fell back to default")
			return nil, nil
		},
	)

	if err == nil || store != nil {
		t.Fatal("missing custom directory accepted")
	}

	if _, err := os.Stat(missing); !errors.Is(
		err, os.ErrNotExist,
	) {
		t.Fatal("missing directory was provisioned")
	}
}

func TestSelectedStorageRejectsConfigurationOverlap(
	t *testing.T,
) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows custom storage validation")
	}

	base := t.TempDir()
	configDirectory := filepath.Join(base, "Config")

	if err := os.Mkdir(configDirectory, 0700); err != nil {
		t.Fatal(err)
	}

	config := storageconfig.Config{
		SchemaVersion: storageconfig.SchemaVersion,
		Mode:          storageconfig.ModeCustom,
		Directory:     configDirectory,
	}

	store, err := openSelectedIncidentStore(
		config,
		configDirectory,
		func() (string, error) {
			return filepath.Join(base, "Default"), nil
		},
		func() (*incident.Store, error) {
			t.Fatal("unsafe custom storage fell back to default")
			return nil, nil
		},
	)

	if err == nil || store != nil {
		t.Fatal("overlapping configuration directory accepted")
	}
}

func TestConfiguredStorageRejectsCorruptConfig(t *testing.T) {
	directory := t.TempDir()

	if err := os.WriteFile(
		filepath.Join(directory, "storage.json"),
		[]byte("invalid JSON"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	store, err := openConfiguredIncidentStore(directory)

	if store != nil ||
		!errors.Is(err, storageconfig.ErrInvalidConfig) {
		t.Fatal("corrupt configuration was not rejected")
	}
}

func TestSelectedStorageRejectsInvalidMode(t *testing.T) {
	store, err := openSelectedIncidentStore(
		storageconfig.Config{},
		t.TempDir(),
		func() (string, error) {
			t.Fatal("invalid configuration reached validation")
			return "", nil
		},
		func() (*incident.Store, error) {
			t.Fatal("invalid configuration fell back to default")
			return nil, nil
		},
	)

	if store != nil ||
		!errors.Is(err, storageconfig.ErrInvalidConfig) {
		t.Fatal("invalid configuration accepted")
	}
}
