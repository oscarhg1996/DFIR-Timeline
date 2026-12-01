package incident

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

var (
	ErrEvidenceOpenBlocked = errors.New(
		"direct evidence opening is restricted",
	)

	ErrEvidenceOpenFailed = errors.New(
		"operating system could not open evidence",
	)

	ErrEvidenceAccessExpired = errors.New(
		"evidence access authorization expired",
	)
)

func permittedEvidenceExtension(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt", ".log", ".csv", ".pdf",
		".png", ".jpg", ".jpeg", ".bmp", ".gif":
		return true
	default:
		return false
	}
}

// OpenEvidenceByID resolves and verifies evidence before
// requesting an explicit operating system action.
func (s *Store) OpenEvidenceByID(
	identifier string,
	eventID string,
	attachmentID string,
	expectedVersion string,
	reveal bool,
	authorized func() bool,
) error {
	return s.withVerifiedEvidence(
		identifier,
		eventID,
		attachmentID,
		expectedVersion,
		func(root *os.Root, attachment timeline.Attachment) error {
			if !reveal &&
				!permittedEvidenceExtension(attachment.OriginalName) {
				return ErrEvidenceOpenBlocked
			}

			relative, err := attachment.RelativePath()

			if err != nil {
				return err
			}

			target := filepath.Join(
				root.Name(),
				filepath.FromSlash(relative),
			)

			if !filepath.IsAbs(target) {
				return ErrEvidenceOpenFailed
			}

			// Check the path used by the native launcher
			// against the file inside the investigation root.
			stored, err := root.Lstat(
				filepath.FromSlash(relative),
			)

			if err != nil {
				return ErrEvidenceIntegrity
			}

			actual, err := os.Lstat(target)

			if err != nil ||
				!actual.Mode().IsRegular() ||
				!os.SameFile(stored, actual) {
				return ErrEvidenceIntegrity
			}

			if reveal {
				target = filepath.Dir(target)
			}

			// Revalidate immediately before the native action.
			if authorized == nil || !authorized() {
				return ErrEvidenceAccessExpired
			}

			return openEvidencePlatform(target)
		},
	)
}
