package incident

import (
	"errors"
	"io"
	"os"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

const MaxEvidenceBatchSize = 250 * 1024 * 1024

var ErrEvidenceBatchTooLarge = errors.New(
	"evidence batch exceeds size limit",
)

// EvidenceUpload represents a caller-controlled file stream.
// The server generates all persisted attachment metadata.
type EvidenceUpload struct {
	OriginalName string
	Reader       io.Reader
}

func validateEvidenceUploads(
	uploads []EvidenceUpload,
	existing int,
) error {
	if existing < 0 ||
		existing > timeline.MaxAttachmentsPerEvent ||
		len(uploads) > timeline.MaxAttachmentsPerEvent-existing {
		return timeline.ErrInvalidAttachment
	}

	for _, upload := range uploads {
		if upload.Reader == nil ||
			!timeline.ValidAttachmentName(upload.OriginalName) {
			return timeline.ErrInvalidAttachment
		}
	}

	return nil
}

// evidenceBudgetReader limits the aggregate number of
// bytes consumed across a batch of supporting files.
type evidenceBudgetReader struct {
	source    io.Reader
	remaining *int64
}

func (r evidenceBudgetReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	if *r.remaining < int64(len(p)) {
		p = p[:int(*r.remaining)+1]
	}

	n, err := r.source.Read(p)

	if int64(n) > *r.remaining {
		return 0, ErrEvidenceBatchTooLarge
	}

	*r.remaining -= int64(n)

	return n, err
}

func copyEvidenceBatch(
	root *os.Root,
	uploads []EvidenceUpload,
	retained []timeline.Attachment,
) ([]timeline.Attachment, error) {
	if err := validateEvidenceUploads(
		uploads, len(retained),
	); err != nil {
		return nil, err
	}

	attachments := make(
		[]timeline.Attachment,
		0,
		len(retained)+len(uploads),
	)

	attachments = append(attachments, retained...)

	// Verify retained evidence before committing
	// an explicit attachment update.
	for _, attachment := range retained {
		if err := verifyEvidence(root, attachment); err != nil {
			return nil, err
		}
	}

	remaining := int64(MaxEvidenceBatchSize)

	for _, upload := range uploads {
		attachment, err := copyEvidence(
			root,
			upload.OriginalName,
			evidenceBudgetReader{
				source:    upload.Reader,
				remaining: &remaining,
			},
		)

		if err != nil {
			// Preserve completed copies for recovery review.
			// The failed individual copy cleans itself up.
			return nil, err
		}

		if err := verifyEvidence(root, attachment); err != nil {
			return nil, err
		}

		attachments = append(attachments, attachment)
	}

	if err := timeline.ValidateAttachments(attachments); err != nil {
		return nil, err
	}

	return attachments, nil
}

// selectRetainedEvidence resolves attachment IDs exclusively
// against the event being edited.
//
// nil preserves every existing attachment.
// An explicit empty slice removes all associations.
func selectRetainedEvidence(
	event timeline.Event,
	retainedIDs []string,
) ([]timeline.Attachment, error) {
	if retainedIDs == nil {
		return append(
			[]timeline.Attachment(nil),
			event.Attachments...,
		), nil
	}

	if len(retainedIDs) > timeline.MaxAttachmentsPerEvent {
		return nil, timeline.ErrInvalidAttachment
	}

	existing := make(map[string]timeline.Attachment)

	for _, attachment := range event.Attachments {
		existing[attachment.ID] = attachment
	}

	retained := make(
		[]timeline.Attachment, 0, len(retainedIDs),
	)

	for _, id := range retainedIDs {
		attachment, exists := existing[id]

		if !exists {
			return nil, timeline.ErrInvalidAttachment
		}

		retained = append(retained, attachment)

		// Prevent duplicate references.
		delete(existing, id)
	}

	return retained, nil
}

func (s *Store) AddEventWithEvidenceByID(
	identifier string,
	expectedRevision uint64,
	expectedVersion string,
	input timeline.EventInput,
	uploads []EvidenceUpload,
	investigator profile.Investigator,
	guards ...EvidenceCommitGuard,
) (VersionedTimeline, error) {
	// Never accept attachment metadata supplied by
	// an external caller.
	if input.Attachments != nil {
		return VersionedTimeline{}, timeline.ErrInvalidAttachment
	}

	if err := validateEvidenceUploads(uploads, 0); err != nil {
		return VersionedTimeline{}, err
	}

	return s.mutateTimelineWithRoot(
		identifier,
		expectedRevision,
		expectedVersion,
		func(root *os.Root, current timeline.Document) (timeline.Document, error) {
			now := time.Now()

			// Validate event fields, revision, clock and
			// document capacity before copying evidence.
			if _, err := current.Add(
				expectedRevision, input, investigator, now,
			); err != nil {
				return timeline.Document{}, err
			}

			attachments, err := copyEvidenceBatch(
				root, uploads, nil,
			)

			if err != nil {
				return timeline.Document{}, err
			}

			input.Attachments = attachments

			return current.Add(
				expectedRevision,
				input,
				investigator,
				now,
			)
		},
		guards...,
	)
}

func (s *Store) EditEventWithEvidenceByID(
	identifier string,
	expectedRevision uint64,
	expectedVersion string,
	eventID string,
	eventRevision uint64,
	input timeline.EventInput,
	retainedIDs []string,
	uploads []EvidenceUpload,
	investigator profile.Investigator,
	guards ...EvidenceCommitGuard,
) (VersionedTimeline, error) {
	if input.Attachments != nil {
		return VersionedTimeline{}, timeline.ErrInvalidAttachment
	}

	return s.mutateTimelineWithRoot(
		identifier,
		expectedRevision,
		expectedVersion,
		func(root *os.Root, current timeline.Document) (timeline.Document, error) {
			now := time.Now()

			var existing timeline.Event
			found := false

			for _, event := range current.Events {
				if event.ID == eventID {
					existing = event
					found = true
					break
				}
			}

			if !found {
				return timeline.Document{}, timeline.ErrEventNotFound
			}

			retained, err := selectRetainedEvidence(
				existing, retainedIDs,
			)

			if err != nil {
				return timeline.Document{}, err
			}

			if err := validateEvidenceUploads(
				uploads, len(retained),
			); err != nil {
				return timeline.Document{}, err
			}

			// Validate the event mutation before copying.
			if _, err := current.Edit(
				expectedRevision,
				eventID,
				eventRevision,
				input,
				investigator,
				now,
			); err != nil {
				return timeline.Document{}, err
			}

			attachments, err := copyEvidenceBatch(
				root, uploads, retained,
			)

			if err != nil {
				return timeline.Document{}, err
			}

			input.Attachments = attachments

			return current.Edit(
				expectedRevision,
				eventID,
				eventRevision,
				input,
				investigator,
				now,
			)
		},
		guards...,
	)
}
