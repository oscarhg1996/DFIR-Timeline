package diagnostics

import (
	"os"
	"syscall"
)

// The operating system releases the exclusive handle
// automatically when the process terminates.
func acquireWriterLock(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}

	handle, err := syscall.CreateFile(
		name,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0,
		nil,
		syscall.OPEN_ALWAYS,
		syscall.FILE_ATTRIBUTE_NORMAL|0x00200000,
		0,
	)

	if err != nil {
		return nil, err
	}

	file := os.NewFile(uintptr(handle), path)

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, os.ErrInvalid
	}

	return file, nil
}
