package storageconfig

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	config := Default()

	if config.Mode != ModeDefault ||
		config.Directory != "" ||
		config.SchemaVersion != SchemaVersion {
		t.Fatalf("unexpected default: %+v", config)
	}

	if err := Validate(config); err != nil {
		t.Fatal(err)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	config := Config{
		SchemaVersion: SchemaVersion,
		Mode:          ModeCustom,
		Directory:     t.TempDir(),
	}

	data, err := Encode(config)

	if err != nil {
		t.Fatal(err)
	}

	decoded, err := Decode(data)

	if err != nil {
		t.Fatal(err)
	}

	if decoded != config {
		t.Fatalf("unexpected decoded config: %+v", decoded)
	}
}

func TestInvalidConfig(t *testing.T) {
	directory := t.TempDir()

	cases := map[string]Config{
		"unsupported schema": {2, ModeDefault, ""},
		"unknown mode":       {1, "unknown", ""},
		"default with path":  {1, ModeDefault, directory},
		"empty custom path":  {1, ModeCustom, ""},
		"relative path":      {1, ModeCustom, "Incidents"},
		"control character":  {1, ModeCustom, directory + "\n"},
		"trailing space":     {1, ModeCustom, directory + " "},
		"invalid UTF8":       {1, ModeCustom, directory + "\xff"},
		"oversized path":     {1, ModeCustom, strings.Repeat("a", 4097)},
		"volume root": {
			1,
			ModeCustom,
			filepath.VolumeName(directory) + string(filepath.Separator),
		},
	}

	for name, config := range cases {
		t.Run(name, func(t *testing.T) {
			if !errors.Is(Validate(config), ErrInvalidConfig) {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}

func TestInvalidJSON(t *testing.T) {
	cases := map[string]string{
		"empty":             "",
		"null":              "null",
		"array":             "[]",
		"missing directory": `{"schema_version":1,"mode":"default"}`,
		"unknown property":  `{"schema_version":1,"mode":"default","directory":"","extra":true}`,
		"duplicate mode":    `{"schema_version":1,"mode":"default","mode":"custom","directory":""}`,
		"ambiguous casing":  `{"schema_version":1,"mode":"default","MODE":"default","directory":""}`,
		"incorrect casing":  `{"schema_version":1,"MODE":"default","directory":""}`,
		"null directory":    `{"schema_version":1,"mode":"default","directory":null}`,
		"incorrect type":    `{"schema_version":1,"mode":123,"directory":""}`,
		"trailing value":    `{"schema_version":1,"mode":"default","directory":""}{}`,
		"oversized":         strings.Repeat(" ", MaxConfigSize+1),
	}

	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode([]byte(data)); !errors.Is(err, ErrInvalidConfig) {
				t.Fatal("invalid JSON accepted")
			}
		})
	}
}

func TestMissingConfigUsesDefault(t *testing.T) {
	directory := t.TempDir()

	store, err := NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	config, err := store.Load()

	if err != nil || config != Default() {
		t.Fatalf("unexpected default: %+v, %v", config, err)
	}

	entries, err := os.ReadDir(directory)

	if err != nil || len(entries) != 0 {
		t.Fatal("loading defaults modified configuration directory")
	}
}

func TestStorePersistsCustomConfig(t *testing.T) {
	directory := t.TempDir()

	store, err := NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	config := Config{
		SchemaVersion: SchemaVersion,
		Mode:          ModeCustom,
		Directory:     t.TempDir(),
	}

	if err := store.Save(config); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	loaded, err := reopened.Load()

	if err != nil || loaded != config {
		t.Fatalf("unexpected persisted config: %+v, %v", loaded, err)
	}

	entries, err := os.ReadDir(config.Directory)

	if err != nil || len(entries) != 0 {
		t.Fatal("saving config modified investigation directory")
	}
}

func TestStoreReturnsToDefault(t *testing.T) {
	store, err := NewStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	custom := Config{
		SchemaVersion: SchemaVersion,
		Mode:          ModeCustom,
		Directory:     t.TempDir(),
	}

	if err := store.Save(custom); err != nil {
		t.Fatal(err)
	}

	if err := store.Save(Default()); err != nil {
		t.Fatal(err)
	}

	loaded, err := store.Load()

	if err != nil || loaded != Default() {
		t.Fatalf("unexpected default: %+v, %v", loaded, err)
	}
}

func TestCorruptConfigDoesNotFallBack(t *testing.T) {
	directory := t.TempDir()

	if err := os.WriteFile(
		filepath.Join(directory, "storage.json"),
		[]byte("invalid JSON"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Load(); !errors.Is(err, ErrInvalidConfig) {
		t.Fatal("corrupt configuration was not rejected")
	}
}

func TestInvalidSavePreservesExistingConfig(t *testing.T) {
	directory := t.TempDir()

	store, err := NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	if err := store.Save(Default()); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(directory, "storage.json")

	before, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	if err := store.Save(Config{}); err == nil {
		t.Fatal("invalid configuration accepted")
	}

	after, err := os.ReadFile(path)

	if err != nil || string(before) != string(after) {
		t.Fatal("existing configuration was modified")
	}
}

func TestConfigRejectsDirectoryInsteadOfFile(t *testing.T) {
	directory := t.TempDir()

	if err := os.Mkdir(
		filepath.Join(directory, "storage.json"),
		0700,
	); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Load(); err == nil {
		t.Fatal("nonregular configuration accepted")
	}

	if err := store.Save(Default()); err == nil {
		t.Fatal("nonregular configuration overwritten")
	}
}

func TestSaveLeavesNoTemporaryFiles(t *testing.T) {
	directory := t.TempDir()

	store, err := NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		if err := store.Save(Default()); err != nil {
			t.Fatal(err)
		}
	}

	entries, err := os.ReadDir(directory)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 ||
		entries[0].Name() != "storage.json" {
		t.Fatal("unexpected configuration files remain")
	}
}
