package storageconfig

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var ErrInvalidLocation = errors.New(
	"invalid or unavailable storage location",
)

// Darwin MNT_LOCAL filesystem flag.
const mountLocal = 0x00001000

// InspectLocation validates an explicitly selected
// existing local directory without writing to it.
func InspectLocation(directory string) error {
	config := Config{
		SchemaVersion: SchemaVersion,
		Mode:          ModeCustom,
		Directory:     directory,
	}

	if Validate(config) != nil {
		return ErrInvalidLocation
	}

	relative, err := filepath.Rel("/", directory)

	if err != nil ||
		relative == "." ||
		!filepath.IsLocal(relative) {
		return ErrInvalidLocation
	}

	current := "/"

	// Reject symbolic links throughout the path.
	for _, component := range strings.Split(relative, "/") {
		if component == "" ||
			!filepath.IsLocal(component) {
			return ErrInvalidLocation
		}

		current = filepath.Join(current, component)

		info, err := os.Lstat(current)

		if err != nil ||
			!info.IsDir() ||
			info.Mode()&os.ModeSymlink != 0 {
			return ErrInvalidLocation
		}

		// Reject nonlocal mounted filesystems.
		var filesystem syscall.Statfs_t

		if err := syscall.Statfs(
			current, &filesystem,
		); err != nil {
			return ErrInvalidLocation
		}

		if filesystem.Flags&mountLocal == 0 {
			return ErrInvalidLocation
		}
	}

	root, err := os.OpenRoot(directory)

	if err != nil {
		return ErrInvalidLocation
	}

	defer root.Close()

	// Do not use an individual investigation
	// directory as the parent storage location.
	_, err = root.Lstat("incident.json")

	if err == nil ||
		!errors.Is(err, os.ErrNotExist) {
		return ErrInvalidLocation
	}

	return nil
}

// ValidateLocation verifies storage and write access.
// Protected-directory separation must be checked
// by the caller before invoking this function.
func ValidateLocation(directory string) error {
	if err := InspectLocation(directory); err != nil {
		return err
	}

	root, err := os.OpenRoot(directory)

	if err != nil {
		return ErrInvalidLocation
	}

	defer root.Close()

	return probeWriteAccess(root)
}
