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
		func(root *os.Root, attachment timeline.Attachment, verified *os.File) error {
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

			// Resolve the destination against the verified file,
			// not merely another independent filesystem lookup.
			if authorized == nil || !authorized() {
				return ErrEvidenceAccessExpired
			}

			verifiedInfo, err := verified.Stat()

			if err != nil ||
				!verifiedInfo.Mode().IsRegular() ||
				verifiedInfo.Size() != attachment.Size {
				return ErrEvidenceIntegrity
			}

			stored, err := root.Lstat(filepath.FromSlash(relative))

			if err != nil ||
				!stored.Mode().IsRegular() ||
				!os.SameFile(verifiedInfo, stored) {
				return ErrEvidenceIntegrity
			}

			actual, err := os.Lstat(target)

			if err != nil ||
				!actual.Mode().IsRegular() ||
				!os.SameFile(verifiedInfo, actual) ||
				actual.Size() != attachment.Size {
				return ErrEvidenceIntegrity
			}

			if reveal {
				target = filepath.Dir(target)
			}

			if !authorized() {
				return ErrEvidenceAccessExpired
			}

			return openEvidencePlatform(target)
		},
	)
}
