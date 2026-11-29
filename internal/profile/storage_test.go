package profile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()

	store, err := NewStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	return store
}

func createTestProfile(t *testing.T, store *Store) {
	t.Helper()

	_, err := store.Create(
		"John",
		"Smith",
		"0042",
	)

	if err != nil {
		t.Fatal(err)
	}
}

func TestMissingProfile(t *testing.T) {
	store := newTestStore(t)

	_, err := store.Load()

	if !errors.Is(err, ErrProfileNotFound) {
		t.Fatal("missing profile was not identified")
	}
}

func TestProfilePersistence(t *testing.T) {
	directory := t.TempDir()

	store, err := NewStore(directory)
	if err != nil {
		t.Fatal(err)
	}

	createTestProfile(t, store)

	reopened, err := NewStore(directory)
	if err != nil {
		t.Fatal(err)
	}

	investigator, err := reopened.Load()
	if err != nil {
		t.Fatal(err)
	}

	if investigator.FullName() != "John Smith" {
		t.Error("investigator information was not preserved")
	}

	valid, err := reopened.VerifyPIN("0042")

	if err != nil || !valid {
		t.Fatal("stored PIN could not be verified")
	}
}

func TestProfileCannotBeCreatedTwice(t *testing.T) {
	store := newTestStore(t)

	createTestProfile(t, store)

	_, err := store.Create(
		"Jane",
		"Doe",
		"5678",
	)

	if !errors.Is(err, ErrProfileExists) {
		t.Error("existing profile was not protected")
	}
}

func TestProfileUpdateName(t *testing.T) {
	store := newTestStore(t)

	createTestProfile(t, store)

	_, err := store.UpdateName(
		"Jane",
		"Doe",
	)

	if err != nil {
		t.Fatal(err)
	}

	investigator, err := store.Load()

	if err != nil {
		t.Fatal(err)
	}

	if investigator.FullName() != "Jane Doe" {
		t.Error("updated investigator name was not preserved")
	}

	valid, err := store.VerifyPIN("0042")

	if err != nil || !valid {
		t.Error("name update changed PIN authentication")
	}
}

func TestProfileChangePIN(t *testing.T) {
	store := newTestStore(t)

	createTestProfile(t, store)

	if err := store.ChangePIN("0042", "9876"); err != nil {
		t.Fatal(err)
	}

	valid, err := store.VerifyPIN("0042")

	if err != nil || valid {
		t.Error("previous PIN remained valid")
	}

	valid, err = store.VerifyPIN("9876")

	if err != nil || !valid {
		t.Error("new PIN was not accepted")
	}
}

func TestIncorrectPINCannotChangePIN(t *testing.T) {
	store := newTestStore(t)

	createTestProfile(t, store)

	err := store.ChangePIN("1111", "9876")

	if !errors.Is(err, ErrIncorrectPIN) {
		t.Error("incorrect PIN authorized credential change")
	}

	valid, err := store.VerifyPIN("0042")

	if err != nil || !valid {
		t.Error("original PIN was not preserved")
	}
}

func TestProfileRejectsRelativeDirectory(t *testing.T) {
	_, err := NewStore("relative")

	if err == nil {
		t.Error("relative storage directory accepted")
	}
}

func TestProfileRejectsCorruptedData(t *testing.T) {
	cases := []string{
		"",
		"{",
		"{}",
		"null",
		`{"schema_version":999}`,
		`{"unexpected_field":true}`,
		strings.Repeat("x", maxProfileSize+1),
	}

	for index, data := range cases {
		store := newTestStore(t)

		err := os.WriteFile(
			store.path,
			[]byte(data),
			0600,
		)

		if err != nil {
			t.Fatal(err)
		}

		_, err = store.Load()

		if !errors.Is(err, ErrInvalidProfile) {
			t.Errorf(
				"corrupted profile case %d accepted",
				index,
			)
		}
	}
}

func TestProfileDoesNotExposeAuthentication(t *testing.T) {
	store := newTestStore(t)

	createTestProfile(t, store)

	investigator, err := store.Load()

	if err != nil {
		t.Fatal(err)
	}

	publicData, err := json.Marshal(investigator)

	if err != nil {
		t.Fatal(err)
	}

	var fields map[string]json.RawMessage

	if err := json.Unmarshal(publicData, &fields); err != nil {
		t.Fatal(err)
	}

	if len(fields) != 2 ||
		fields["first_name"] == nil ||
		fields["last_name"] == nil {
		t.Error("unexpected public profile fields")
	}

	privateData, err := os.ReadFile(store.path)

	if err != nil {
		t.Fatal(err)
	}

	var record map[string]json.RawMessage

	if err := json.Unmarshal(privateData, &record); err != nil {
		t.Fatal(err)
	}

	var authentication map[string]json.RawMessage

	if err := json.Unmarshal(
		record["authentication"],
		&authentication,
	); err != nil {
		t.Fatal(err)
	}

	if len(authentication) != 4 {
		t.Error("unexpected stored authentication fields")
	}

	if _, exists := authentication["pin"]; exists {
		t.Error("plaintext PIN field persisted")
	}
}

func TestProfileTemporaryFilesAreRemoved(t *testing.T) {
	store := newTestStore(t)

	createTestProfile(t, store)

	_, err := store.UpdateName("Jane", "Doe")

	if err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(
		filepath.Dir(store.path),
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 ||
		entries[0].Name() != "profile.json" {
		t.Error("unexpected files in profile directory")
	}
}

func TestDefaultDirectoryWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-specific configuration directory")
	}

	directory := t.TempDir()

	t.Setenv("LOCALAPPDATA", directory)

	actual, err := DefaultDirectory()

	if err != nil {
		t.Fatal(err)
	}

	expected := filepath.Join(
		directory,
		"DFIR-Timeline",
	)

	if actual != expected {
		t.Error("unexpected configuration directory")
	}
}

func TestDefaultDirectoryRejectsInvalidWindowsPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-specific configuration directory")
	}

	for _, value := range []string{"", "relative"} {
		t.Setenv("LOCALAPPDATA", value)

		if _, err := DefaultDirectory(); err == nil {
			t.Error("invalid configuration directory accepted")
		}
	}
}

func TestProfileOperationsWithoutExistingProfile(t *testing.T) {
	store := newTestStore(t)

	if _, err := store.VerifyPIN("1234"); !errors.Is(err, ErrProfileNotFound) {
		t.Error("missing profile PIN verification not rejected")
	}

	if _, err := store.UpdateName("Jane", "Doe"); !errors.Is(err, ErrProfileNotFound) {
		t.Error("missing profile name update not rejected")
	}

	if err := store.ChangePIN("1234", "5678"); !errors.Is(err, ErrProfileNotFound) {
		t.Error("missing profile PIN change not rejected")
	}
}

func TestProfileCreationRejectsInvalidInput(t *testing.T) {
	store := newTestStore(t)

	if _, err := store.Create("", "Smith", "1234"); !errors.Is(err, ErrInvalidName) {
		t.Error("invalid investigator name accepted")
	}

	if _, err := store.Create("John", "Smith", "12"); !errors.Is(err, ErrInvalidPIN) {
		t.Error("invalid PIN accepted")
	}

	if _, err := store.Load(); !errors.Is(err, ErrProfileNotFound) {
		t.Error("invalid setup created a profile")
	}
}

func TestProfileRejectsInvalidUpdates(t *testing.T) {
	store := newTestStore(t)

	createTestProfile(t, store)

	if _, err := store.UpdateName("", "Smith"); !errors.Is(err, ErrInvalidName) {
		t.Error("invalid name update accepted")
	}

	if err := store.ChangePIN("0042", "12"); !errors.Is(err, ErrInvalidPIN) {
		t.Error("invalid replacement PIN accepted")
	}

	investigator, err := store.Load()

	if err != nil {
		t.Fatal(err)
	}

	if investigator.FullName() != "John Smith" {
		t.Error("invalid update modified investigator information")
	}

	valid, err := store.VerifyPIN("0042")

	if err != nil || !valid {
		t.Error("invalid update modified original PIN")
	}
}

func TestProfileRejectsDirectoryAsProfileFile(t *testing.T) {
	store := newTestStore(t)

	if err := os.Mkdir(store.path, 0700); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Load(); !errors.Is(err, ErrInvalidProfile) {
		t.Error("directory accepted as profile file")
	}
}

func TestProfileCreationFailsWhenDirectoryIsBlocked(t *testing.T) {
	directory := filepath.Join(
		t.TempDir(),
		"blocked",
	)

	if err := os.WriteFile(
		directory,
		[]byte("synthetic test file"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(directory)

	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Create("John", "Smith", "1234"); err == nil {
		t.Error("profile creation unexpectedly succeeded")
	}

	data, err := os.ReadFile(directory)

	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "synthetic test file" {
		t.Error("existing file was modified")
	}
}

func TestProfileRejectsTrailingJSON(t *testing.T) {
	store := newTestStore(t)

	createTestProfile(t, store)

	file, err := os.OpenFile(
		store.path,
		os.O_APPEND|os.O_WRONLY,
		0600,
	)

	if err != nil {
		t.Fatal(err)
	}

	_, writeErr := file.WriteString("\n{}")
	closeErr := file.Close()

	if writeErr != nil {
		t.Fatal(writeErr)
	}

	if closeErr != nil {
		t.Fatal(closeErr)
	}

	if _, err := store.Load(); !errors.Is(err, ErrInvalidProfile) {
		t.Error("trailing JSON content accepted")
	}
}

func TestProfileRejectsDuplicateProperties(t *testing.T) {
	store := newTestStore(t)

	createTestProfile(t, store)

	original, err := os.ReadFile(store.path)

	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		old  string
		new  string
	}{
		{
			"Duplicate schema version",
			`"schema_version": 1`,
			`"schema_version": 1, "schema_version": 1`,
		},
		{
			"Case insensitive duplicate",
			`"schema_version": 1`,
			`"schema_version": 1, "SCHEMA_VERSION": 1`,
		},
		{
			"Duplicate investigator name",
			`"first_name": "John"`,
			`"first_name": "John", "first_name": "Jane"`,
		},
		{
			"Duplicate authentication algorithm",
			`"algorithm": "pbkdf2-sha256"`,
			`"algorithm": "pbkdf2-sha256", "algorithm": "pbkdf2-sha256"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			modified := strings.Replace(
				string(original),
				tc.old,
				tc.new,
				1,
			)

			if modified == string(original) {
				t.Fatal("test fixture was not modified")
			}

			if err := os.WriteFile(
				store.path,
				[]byte(modified),
				0600,
			); err != nil {
				t.Fatal(err)
			}

			if _, err := store.Load(); !errors.Is(err, ErrInvalidProfile) {
				t.Error("ambiguous profile accepted")
			}
		})
	}
}
