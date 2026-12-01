package storageconfig

import (
	"errors"
	"os"
	"path/filepath"
)

// existingAncestors collects filesystem identities for
// a path and its existing ancestor directories.
func existingAncestors(directory string) ([]os.FileInfo, error) {
	if !filepath.IsAbs(directory) ||
		filepath.Clean(directory) != directory {
		return nil, ErrInvalidLocation
	}

	var identities []os.FileInfo

	current := directory

	for {
		info, err := os.Stat(current)

		if err == nil {
			if !info.IsDir() {
				return nil, ErrInvalidLocation
			}

			identities = append(identities, info)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}

		parent := filepath.Dir(current)

		if parent == current {
			break
		}

		current = parent
	}

	return identities, nil
}

func matchesIdentity(
	expected os.FileInfo,
	identities []os.FileInfo,
) bool {
	for _, identity := range identities {
		if os.SameFile(expected, identity) {
			return true
		}
	}

	return false
}

// ValidatePhysicalSeparation supplements lexical path
// validation with filesystem identity comparisons.
func ValidatePhysicalSeparation(
	candidate string,
	configDirectory string,
	defaultDirectory string,
	currentDirectory string,
) error {
	if err := ValidateSeparation(
		candidate,
		configDirectory,
		defaultDirectory,
		currentDirectory,
	); err != nil {
		return err
	}

	candidateInfo, err := os.Stat(candidate)

	if err != nil || !candidateInfo.IsDir() {
		return ErrInvalidLocation
	}

	candidateAncestors, err := existingAncestors(candidate)

	if err != nil {
		return err
	}

	protected := []struct {
		directory string
		allowSame bool
	}{
		{configDirectory, false},
		{defaultDirectory, true},
		{currentDirectory, true},
	}

	for _, location := range protected {
		if location.directory == "" {
			continue
		}

		info, err := os.Stat(location.directory)

		if err == nil {
			if !info.IsDir() {
				return ErrInvalidLocation
			}

			if os.SameFile(candidateInfo, info) {
				if !location.allowSame {
					return ErrInvalidLocation
				}

				continue
			}

			if matchesIdentity(info, candidateAncestors) {
				return ErrInvalidLocation
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}

		ancestors, err := existingAncestors(
			location.directory,
		)

		if err != nil {
			return err
		}

		if matchesIdentity(candidateInfo, ancestors) {
			return ErrInvalidLocation
		}
	}

	return nil
}
