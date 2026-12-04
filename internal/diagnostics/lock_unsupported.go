//go:build !windows && !darwin && !linux

package diagnostics

import (
	"errors"
	"os"
)

func acquireWriterLock(path string) (*os.File, error) {
	return nil, errors.New("unsupported diagnostic locking platform")
}
