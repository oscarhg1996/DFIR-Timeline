//go:build windows || darwin

package storageconfig

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
)

func probeWriteAccess(root *os.Root) error {
	var randomBytes [16]byte

	if _, err := rand.Read(randomBytes[:]); err != nil {
		return err
	}

	name := ".storage-probe-" +
		hex.EncodeToString(randomBytes[:]) + ".tmp"

	file, err := root.OpenFile(
		name,
		os.O_CREATE|os.O_EXCL|os.O_WRONLY,
		0600,
	)

	if err != nil {
		return ErrInvalidLocation
	}

	_, writeErr := file.Write([]byte("storage validation\n"))
	syncErr := file.Sync()
	closeErr := file.Close()
	removeErr := root.Remove(name)

	if err := errors.Join(
		writeErr,
		syncErr,
		closeErr,
		removeErr,
	); err != nil {
		return errors.Join(ErrInvalidLocation, err)
	}

	return nil
}
