package folderpicker

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSuccessfulHRESULT(t *testing.T) {
	for _, result := range []uintptr{0, 1} {
		if err := checkHRESULT(result); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCancelledHRESULT(t *testing.T) {
	if !errors.Is(
		checkHRESULT(cancelledHRESULT),
		ErrCancelled,
	) {
		t.Fatal("cancellation not recognized")
	}
}

func TestFailedHRESULT(t *testing.T) {
	if err := checkHRESULT(0x80004005); err == nil {
		t.Fatal("failed COM operation accepted")
	}
}

func TestManualFolderSelection(t *testing.T) {
	if os.Getenv("DFIR_TEST_FOLDER_PICKER") != "1" {
		t.Skip("interactive folder picker test")
	}

	directory, err := PickDirectory()

	if err != nil {
		t.Fatal(err)
	}

	if !filepath.IsAbs(directory) {
		t.Fatal("selected directory is not absolute")
	}

	info, err := os.Stat(directory)

	if err != nil {
		t.Fatal(err)
	}

	if !info.IsDir() {
		t.Fatal("selection is not a directory")
	}

	t.Logf("Selected directory: %s", directory)
}

func TestManualFolderCancellation(t *testing.T) {
	if os.Getenv("DFIR_TEST_FOLDER_PICKER") != "1" {
		t.Skip("interactive folder picker test")
	}

	directory, err := PickDirectory()

	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("expected cancellation, received: %v", err)
	}

	if directory != "" {
		t.Fatal("cancelled dialog returned a directory")
	}
}
