package hunt

import (
	"errors"
	"os"
)

const StorageDirectoryName = "Hunts"

// OpenWithin provisions hunt storage inside an existing
// approved filesystem root.
func OpenWithin(parent *os.Root) (*Store, error) {
	if parent == nil {
		return nil, ErrInvalidStorage
	}

	if err := parent.Mkdir(
		StorageDirectoryName, 0700,
	); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}

	info, err := parent.Lstat(StorageDirectoryName)

	if err != nil {
		return nil, err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrInvalidStorage
	}

	root, err := parent.OpenRoot(StorageDirectoryName)

	if err != nil {
		return nil, err
	}

	return &Store{root: root}, nil
}
