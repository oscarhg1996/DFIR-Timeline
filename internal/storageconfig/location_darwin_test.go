//go:build darwin

package storageconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func localTestDirectory(t *testing.T) string {
	t.Helper()

	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	return directory
}

func TestDarwinStorageValidation(t *testing.T) {
	directory := localTestDirectory(t)

	if err := InspectLocation(directory); err != nil {
		t.Fatal(err)
	}

	if err := ValidateLocation(directory); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Fatal("storage validation left temporary files")
	}
}

func TestDarwinRejectInvalidPaths(t *testing.T) {
	for _, directory := range []string{
		"",
		"/",
		"relative/path",
		"/tmp/../tmp",
		"/path\x00invalid",
	} {
		if InspectLocation(directory) == nil {
			t.Errorf("accepted invalid path: %q", directory)
		}
	}
}

func TestDarwinRejectMissingDirectory(t *testing.T) {
	directory := filepath.Join(
		localTestDirectory(t), "missing",
	)

	if InspectLocation(directory) == nil {
		t.Fatal("accepted nonexistent directory")
	}
}

func TestDarwinRejectRegularFile(t *testing.T) {
	directory := localTestDirectory(t)
	file := filepath.Join(directory, "file.txt")

	if err := os.WriteFile(file, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}

	if InspectLocation(file) == nil {
		t.Fatal("accepted regular file")
	}
}

func TestDarwinRejectSymbolicLinks(t *testing.T) {
	directory := localTestDirectory(t)
	target := filepath.Join(directory, "target")
	link := filepath.Join(directory, "link")

	if err := os.MkdirAll(
		filepath.Join(target, "child"), 0700,
	); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	for _, candidate := range []string{
		link,
		filepath.Join(link, "child"),
	} {
		if InspectLocation(candidate) == nil {
			t.Fatal("accepted symbolic link in storage path")
		}
	}
}

func TestDarwinRejectInvestigationDirectory(t *testing.T) {
	directory := localTestDirectory(t)

	if err := os.WriteFile(
		filepath.Join(directory, "incident.json"),
		[]byte("{}"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	if InspectLocation(directory) == nil {
		t.Fatal("accepted individual investigation directory")
	}
}

func TestDarwinRejectReadOnlyStorage(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("write permission test requires ordinary user")
	}

	directory := localTestDirectory(t)

	if err := os.Chmod(directory, 0500); err != nil {
		t.Fatal(err)
	}

	defer os.Chmod(directory, 0700)

	if ValidateLocation(directory) == nil {
		t.Fatal("accepted read-only storage")
	}
}
