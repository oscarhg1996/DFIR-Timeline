package incident

import (
	"errors"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestDefaultStorageDirectory(t *testing.T) {
	directory, err := DefaultStorageDirectory()

	if runtime.GOOS == "windows" {
		if err != nil {
			t.Fatal(err)
		}

		if directory != `C:\DFIR-Timeline\Incidents` {
			t.Error("unexpected Windows default directory")
		}

		return
	}

	if !errors.Is(err, ErrUnsupportedPlatform) {
		t.Error("unexpected platform behavior")
	}
}

func TestDirectoryTitle(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"PowerShell Activity", "PowerShell-Activity"},
		{"../../outside", "outside"},
		{`C:\Windows\System32`, "C-Windows-System32"},
		{"Incident: 001", "Incident-001"},
		{"Name...   Test", "Name-Test"},
		{"!!!", "Incident"},
		{"调查", "Incident"},
		{"", "Incident"},
		{"CON", "CON"},
		{"Suspicious_Activity", "Suspicious-Activity"},
		{
			strings.Repeat("a", 100),
			strings.Repeat("a", MaxDirectoryTitleLength),
		},
	}

	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			actual := directoryTitle(tc.input)

			if actual != tc.expected {
				t.Errorf(
					"expected %q, received %q",
					tc.expected,
					actual,
				)
			}
		})
	}
}

func TestDirectoryName(t *testing.T) {
	record := testIncident(t)

	name, err := DirectoryName(record)

	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasSuffix(name, "-"+record.ID) {
		t.Error("directory missing incident identifier")
	}

	if filepath.Base(name) != name {
		t.Error("directory contains path components")
	}

	safe := regexp.MustCompile(`^[A-Za-z0-9-]+$`)

	if !safe.MatchString(name) {
		t.Error("directory contains unsafe characters")
	}
}

func TestDirectoryNameRejectsInvalidIncident(t *testing.T) {
	record := testIncident(t)

	record.ID = "../outside"

	_, err := DirectoryName(record)

	if !errors.Is(err, ErrInvalidID) {
		t.Error("invalid incident identifier accepted")
	}
}

func TestDirectoryNamesRemainUnique(t *testing.T) {
	first := testIncident(t)
	second := testIncident(t)

	firstName, err := DirectoryName(first)

	if err != nil {
		t.Fatal(err)
	}

	secondName, err := DirectoryName(second)

	if err != nil {
		t.Fatal(err)
	}

	if firstName == secondName {
		t.Error("separate incidents share directory names")
	}
}

func TestValidateStorageLocation(t *testing.T) {
	if err := validateStorageLocation(t.TempDir()); err != nil {
		t.Fatal(err)
	}

	invalid := []string{
		"",
		"relative",
		"../outside",
		"invalid\x00path",
	}

	if runtime.GOOS == "windows" {
		invalid = append(invalid,
			`C:\`,
			`C:relative`,
			`C:\DFIR-Timeline\..\Windows`,
			`\\server\share\incidents`,
			`\\?\C:\Incidents`,
			`\\.\PhysicalDrive0`,
			`C:\Incidents:stream`,
			`C:\NUL\Incidents`,
			`C:\COM1.txt\Incidents`,
			`C:\Incidents.\Case`,
		)
	} else {
		invalid = append(invalid, "/")
	}

	for _, directory := range invalid {
		t.Run(directory, func(t *testing.T) {
			if err := validateStorageLocation(directory); err == nil {
				t.Error("invalid storage location accepted")
			}
		})
	}
}
