package incident

import (
	"errors"
	"io"
	"os"
)

// writeExclusive creates and synchronizes a new file.
// It never overwrites an existing file.
func writeExclusive(
	root *os.Root,
	name string,
	data []byte,
) error {
	file, err := root.OpenFile(
		name,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0600,
	)

	if err != nil {
		return err
	}

	written, writeErr := file.Write(data)

	if writeErr == nil && written != len(data) {
		writeErr = io.ErrShortWrite
	}

	var syncErr error

	if writeErr == nil {
		syncErr = file.Sync()
	}

	closeErr := file.Close()

	return errors.Join(
		writeErr,
		syncErr,
		closeErr,
	)
}

// replaceIncident writes a synchronized temporary file
// before attempting to replace the current incident record.
func replaceIncident(
	root *os.Root,
	data []byte,
) error {
	identifier, err := generateIncidentID()

	if err != nil {
		return err
	}

	temporaryName := ".pending-" +
		identifier + ".json"

	if err := writeExclusive(
		root,
		temporaryName,
		data,
	); err != nil {
		return err
	}

	// If replacement fails, retain the temporary file.
	// Recovery logic will evaluate it separately.
	if err := root.Rename(
		temporaryName,
		"incident.json",
	); err != nil {
		return err
	}

	return nil
}
