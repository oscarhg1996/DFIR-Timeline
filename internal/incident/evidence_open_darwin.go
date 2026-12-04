package incident

import (
	"context"
	"os/exec"
	"path/filepath"
	"time"
)

// openEvidencePlatform requests the native macOS
// handler for a previously validated evidence path.
func openEvidencePlatform(target string) error {
	if !filepath.IsAbs(target) {
		return ErrEvidenceOpenFailed
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 5*time.Second,
	)
	defer cancel()

	command := exec.CommandContext(
		ctx, "/usr/bin/open", target,
	)

	command.Dir = "/"

	if err := command.Run(); err != nil {
		return ErrEvidenceOpenFailed
	}

	return nil
}
