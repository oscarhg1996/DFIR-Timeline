package storageconfig

import (
	"path/filepath"
	"runtime"
	"strings"
)

// sameLocation compares normalized filesystem paths.
func sameLocation(first, second string) bool {
	first = filepath.Clean(first)
	second = filepath.Clean(second)

	if runtime.GOOS == "windows" {
		return strings.EqualFold(first, second)
	}

	return first == second
}

// containsLocation reports whether candidate is equal to
// or located beneath parent.
func containsLocation(parent, candidate string) bool {
	if sameLocation(parent, candidate) {
		return true
	}
	// Conservatively reject case-insensitive overlaps
	// on macOS, including case-sensitive volumes.
	if runtime.GOOS == "darwin" {
		parent = strings.ToLower(parent)
		candidate = strings.ToLower(candidate)
	}

	relative, err := filepath.Rel(parent, candidate)
	if err == nil && relative == "." {
		return true
	}

	if err != nil {
		return false
	}

	return relative != "." &&
		relative != ".." &&
		filepath.IsLocal(relative)
}

// locationsOverlap checks both parent-child directions.
func locationsOverlap(first, second string) bool {
	return containsLocation(first, second) ||
		containsLocation(second, first)
}

// ValidateSeparation prevents storage from overlapping
// application configuration or other known storage roots.
//
// All supplied paths must already be absolute and normalized.
// This check does not replace filesystem identity validation.
func ValidateSeparation(
	candidate string,
	configDirectory string,
	defaultDirectory string,
	currentDirectory string,
) error {
	paths := []string{
		candidate,
		configDirectory,
		defaultDirectory,
	}

	if currentDirectory != "" {
		paths = append(paths, currentDirectory)
	}

	for _, path := range paths {
		if !filepath.IsAbs(path) ||
			filepath.Clean(path) != path {
			return ErrInvalidLocation
		}
	}

	if locationsOverlap(candidate, configDirectory) {
		return ErrInvalidLocation
	}

	for _, existing := range []string{
		defaultDirectory,
		currentDirectory,
	} {
		if existing == "" ||
			sameLocation(candidate, existing) {
			continue
		}

		if locationsOverlap(candidate, existing) {
			return ErrInvalidLocation
		}
	}

	return nil
}
