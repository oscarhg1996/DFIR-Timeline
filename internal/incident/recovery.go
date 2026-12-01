package incident

import (
	"errors"
	"fmt"
	"os"
)

var ErrRecoveryConflict = errors.New(
	"existing recovery snapshot differs from current incident",
)

// recoveryFilename creates a controlled filename
// from an application-managed revision number.
func recoveryFilename(revision uint64) string {
	return fmt.Sprintf(
		"revision-%06d.json",
		revision,
	)
}

// preserveRevision stores a previous valid incident revision
// before the authoritative incident record is replaced.
func preserveRevision(
	root *os.Root,
	record Incident,
) error {
	data, err := Encode(record)

	if err != nil {
		return err
	}

	info, err := root.Lstat("recovery")

	if err != nil {
		return err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return ErrInvalidIncidentDirectory
	}

	recoveryRoot, err := root.OpenRoot("recovery")

	if err != nil {
		return err
	}

	defer recoveryRoot.Close()

	name := recoveryFilename(record.Revision)

	err = writeExclusive(
		recoveryRoot,
		name,
		data,
	)

	if err == nil {
		return nil
	}

	if !errors.Is(err, os.ErrExist) {
		return err
	}

	// A previous save attempt may already have created
	// this recovery snapshot. Validate before reusing it.
	info, err = recoveryRoot.Lstat(name)

	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() ||
		info.Size() > MaxIncidentFileSize {
		return ErrRecoveryConflict
	}

	file, err := recoveryRoot.OpenFile(name, os.O_RDWR, 0)

	if err != nil {
		return err
	}

	defer file.Close()

	existing, err := Decode(file)

	if err != nil {
		return ErrRecoveryConflict
	}

	if existing.ID != record.ID ||
		existing.SchemaVersion != record.SchemaVersion ||
		existing.Revision != record.Revision ||
		existing.Metadata != record.Metadata ||
		existing.Settings != record.Settings ||
		!existing.CreatedAt.Equal(record.CreatedAt) ||
		!existing.UpdatedAt.Equal(record.UpdatedAt) {
		return ErrRecoveryConflict
	}

	return file.Sync()
}
