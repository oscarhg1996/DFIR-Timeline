package browser

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsSystemDirectory(t *testing.T) {
	directory, err := windowsSystemDirectory()
	if err != nil {
		t.Fatal("system directory resolution failed")
	}

	if !filepath.IsAbs(directory) {
		t.Fatal("system directory is not an absolute path")
	}

	info, err := os.Stat(directory)
	if err != nil {
		t.Fatal("system directory is unavailable")
	}

	if !info.IsDir() {
		t.Fatal("resolved system path is not a directory")
	}
}

func TestWindowsShellLibraryAvailability(t *testing.T) {
	directory, err := windowsSystemDirectory()
	if err != nil {
		t.Fatal("system directory resolution failed")
	}

	path := filepath.Join(directory, "shell32.dll")

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal("system shell library is unavailable")
	}

	if !info.Mode().IsRegular() {
		t.Fatal("system shell library is not a regular file")
	}
}

func TestOpenWindowsRejectsInvalidURL(t *testing.T) {
	targets := []string{
		"https://example.com/",
		"file:///C:/Windows/",
		"http://127.0.0.1:12345/#invalid",
		"http://127.0.0.1:12345/;whoami",
	}

	for _, target := range targets {
		if !errors.Is(
			openWindows(target),
			errInvalidURL,
		) {
			t.Error("Windows launcher accepted an invalid URL")
		}
	}
}
