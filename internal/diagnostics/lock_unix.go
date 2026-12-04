//go:build darwin || linux

package diagnostics

import (
	"os"
	"syscall"
)

func acquireWriterLock(path string) (*os.File, error) {
	fd, err := syscall.Open(
		path,
		syscall.O_CREAT|
			syscall.O_RDWR|
			syscall.O_NOFOLLOW|
			syscall.O_CLOEXEC|
			syscall.O_NONBLOCK,
		0600,
	)

	if err != nil {
		return nil, err
	}

	file := os.NewFile(uintptr(fd), path)

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, os.ErrInvalid
	}

	if err := syscall.Flock(
		fd,
		syscall.LOCK_EX|syscall.LOCK_NB,
	); err != nil {
		file.Close()
		return nil, err
	}

	return file, nil
}
