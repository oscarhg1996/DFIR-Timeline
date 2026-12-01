package incident

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// OpenDefaultStore provisions the configured platform default
// and opens it for incident storage.
func OpenDefaultStore() (*Store, error) {
	directory, err := DefaultStorageDirectory()

	if err != nil {
		return nil, err
	}

	return provisionStore(directory)
}

// provisionStore creates an approved directory if necessary.
// It does not request elevation or modify existing permissions.
func provisionStore(directory string) (*Store, error) {
	if err := validateStorageLocation(directory); err != nil {
		return nil, err
	}

	volume := filepath.VolumeName(directory)

	anchor := volume + string(filepath.Separator)

	relative, err := filepath.Rel(anchor, directory)

	if err != nil {
		return nil, ErrInvalidStorageLocation
	}

	if !filepath.IsLocal(relative) || relative == "." {
		return nil, ErrInvalidStorageLocation
	}

	root, err := os.OpenRoot(anchor)

	if err != nil {
		return nil, fmt.Errorf(
			"%w: %w",
			ErrStorageUnavailable,
			err,
		)
	}

	defer root.Close()

	current := ""

	for _, component := range strings.Split(
		relative,
		string(filepath.Separator),
	) {
		current = filepath.Join(current, component)

		if err := root.Mkdir(current, 0700); err != nil &&
			!os.IsExist(err) {
			return nil, fmt.Errorf(
				"%w: %w",
				ErrStorageUnavailable,
				err,
			)
		}

		info, err := root.Lstat(current)

		if err != nil {
			return nil, err
		}

		if !info.IsDir() ||
			info.Mode()&os.ModeSymlink != 0 {
			return nil, ErrInvalidStorageLocation
		}
	}

	storageRoot, err := root.OpenRoot(relative)

	if err != nil {
		return nil, fmt.Errorf(
			"%w: %w",
			ErrStorageUnavailable,
			err,
		)
	}

	return &Store{
		root: storageRoot,
	}, nil
}
