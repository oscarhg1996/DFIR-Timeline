package folderpicker

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var ErrCancelled = errors.New(
	"directory selection cancelled",
)

const directoryScript = `
try
    set selectedFolder to choose folder with prompt "Select DFIR-Timeline Investigation Storage"
    return POSIX path of selectedFolder
on error number -128
    return "CANCELLED"
end try
`

// PickDirectory displays the native macOS folder picker.
// The selected path requires separate storage validation.
func PickDirectory() (string, error) {
	ctx, cancel := context.WithTimeout(
		context.Background(), 2*time.Minute,
	)
	defer cancel()

	command := exec.CommandContext(
		ctx,
		"/usr/bin/osascript",
		"-e",
		directoryScript,
	)

	command.Dir = "/"

	output, err := command.Output()
	if err != nil {
		return "", errors.New(
			"native directory selection failed",
		)
	}

	selected := strings.TrimSuffix(
		string(output), "\n",
	)

	if selected == "CANCELLED" {
		return "", ErrCancelled
	}

	if len(selected) > 32768 ||
		!filepath.IsAbs(selected) ||
		strings.ContainsAny(selected, "\x00\r\n") {
		return "", errors.New(
			"invalid selected directory",
		)
	}

	return filepath.Clean(selected), nil
}
