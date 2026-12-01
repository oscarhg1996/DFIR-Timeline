package incident

import (
	"errors"
	"os"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

var (
	ErrEvidenceNotFound = errors.New(
		"evidence attachment not found",
	)

	ErrEvidenceIntegrity = errors.New(
		"stored evidence integrity could not be verified",
	)
)

// withVerifiedEvidence resolves an active event attachment
// through the investigation storage boundary.
//
// The caller supplies identifiers, never filesystem paths.
func (s *Store) withVerifiedEvidence(
	identifier string,
	eventID string,
	attachmentID string,
	expectedVersion string,
	action func(*os.Root, timeline.Attachment, *os.File) error,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	root, err := s.openTimelineRootLocked(identifier)

	if err != nil {
		return err
	}

	defer root.Close()

	document, err := loadTimelineLocked(
		root, identifier,
	)

	if err != nil {
		return err
	}

	version, err := timeline.Version(document)

	if err != nil {
		return err
	}

	if expectedVersion == "" ||
		version != expectedVersion {
		return timeline.ErrTimelineConflict
	}

	for _, event := range document.Events {
		if event.ID != eventID {
			continue
		}

		for _, attachment := range event.Attachments {
			if attachment.ID != attachmentID {
				continue
			}

			var actionErr error

			err := withVerifiedEvidenceFile(
				root,
				attachment,
				func(file *os.File) error {
					if action != nil {
						actionErr = action(root, attachment, file)
					}

					return nil
				},
			)

			if err != nil {
				return errors.Join(ErrEvidenceIntegrity, err)
			}

			return actionErr
		}

		return ErrEvidenceNotFound
	}

	return timeline.ErrEventNotFound
}

// VerifyEvidenceByID verifies the stored attachment
// without modifying the timeline or its audit history.
func (s *Store) VerifyEvidenceByID(
	identifier string,
	eventID string,
	attachmentID string,
	expectedVersion string,
) error {
	return s.withVerifiedEvidence(
		identifier,
		eventID,
		attachmentID,
		expectedVersion,
		nil,
	)
}
