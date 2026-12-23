package hunt

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"regexp"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

const MaxEvidenceSize = 25 * 1024 * 1024
const MaxEvidencePerActivity = 20
const MaxHuntEvidenceBytes int64 = 1024 * 1024 * 1024
const MaxHuntEvidenceFiles = 4096

var ErrEvidenceQuota = errors.New("hunt evidence quota exceeded")

func checkEvidenceQuota(root *os.Root, incoming int64) error {
	directory, err := root.Open(".")
	if err != nil {
		return err
	}
	defer directory.Close()

	var total int64
	var count int

	for {
		entries, readErr := directory.ReadDir(128)

		for _, entry := range entries {
			count++

			if count >= MaxHuntEvidenceFiles {
				return ErrEvidenceQuota
			}

			info, err := root.Lstat(entry.Name())
			if err != nil {
				return err
			}

			if !info.Mode().IsRegular() {
				return ErrInvalidStorage
			}

			size := info.Size()

			if size < 0 ||
				size > MaxHuntEvidenceBytes-total {
				return ErrEvidenceQuota
			}

			total += size
		}

		if errors.Is(readErr, io.EOF) {
			break
		}

		if readErr != nil {
			return readErr
		}
	}

	if incoming < 0 ||
		incoming > MaxHuntEvidenceBytes-total {
		return ErrEvidenceQuota
	}

	return nil
}

var (
	ErrInvalidEvidence   = errors.New("invalid hunt evidence")
	ErrEvidenceTooLarge  = errors.New("hunt evidence exceeds size limit")
	ErrEvidenceNotFound  = errors.New("hunt evidence not found")
	ErrEvidenceIntegrity = errors.New("hunt evidence integrity failed")
)

var evidenceDigestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Evidence struct {
	ID           string    `json:"id"`
	OriginalName string    `json:"original_name"`
	Size         int64     `json:"size"`
	SHA256       string    `json:"sha256"`
	AttachedAt   time.Time `json:"attached_at"`
}

// EvidenceCommitGuard permits the server to revalidate the
// authenticated session immediately before persistence.
type EvidenceCommitGuard func(func() error) error

func (e Evidence) Validate() error {
	if !idPattern.MatchString(e.ID) ||
		!timeline.ValidAttachmentName(e.OriginalName) ||
		e.Size < 0 ||
		e.Size > MaxEvidenceSize ||
		!evidenceDigestPattern.MatchString(e.SHA256) ||
		!validTimestamp(e.AttachedAt) {

		return ErrInvalidEvidence
	}

	return nil
}

func evidenceFilename(identifier string) string {
	return identifier + ".bin"
}

func evidenceDigest(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func readVerifiedEvidence(
	root *os.Root,
	attachment Evidence,
) ([]byte, error) {
	if err := attachment.Validate(); err != nil {
		return nil, err
	}

	evidence, err := openCheckedDirectory(root, "evidence")

	if err != nil {
		return nil, errors.Join(ErrEvidenceIntegrity, err)
	}

	defer evidence.Close()

	name := evidenceFilename(attachment.ID)

	info, err := evidence.Lstat(name)

	if err != nil ||
		!info.Mode().IsRegular() ||
		info.Size() != attachment.Size {

		return nil, ErrEvidenceIntegrity
	}

	file, err := evidence.Open(name)

	if err != nil {
		return nil, errors.Join(ErrEvidenceIntegrity, err)
	}

	defer file.Close()

	opened, err := file.Stat()

	if err != nil ||
		!opened.Mode().IsRegular() ||
		!os.SameFile(info, opened) {

		return nil, ErrEvidenceIntegrity
	}

	data, err := io.ReadAll(
		io.LimitReader(file, MaxEvidenceSize+1),
	)

	if err != nil {
		return nil, errors.Join(ErrEvidenceIntegrity, err)
	}

	if int64(len(data)) != attachment.Size ||
		evidenceDigest(data) != attachment.SHA256 {

		return nil, ErrEvidenceIntegrity
	}

	finalInfo, err := file.Stat()

	if err != nil ||
		!os.SameFile(opened, finalInfo) ||
		finalInfo.Size() != attachment.Size ||
		!finalInfo.ModTime().Equal(opened.ModTime()) {

		return nil, ErrEvidenceIntegrity
	}

	return data, nil
}

func findActivity(record Hunt, identifier string) int {
	if !idPattern.MatchString(identifier) {
		return -1
	}

	for index, activity := range record.Activities {
		if activity.ID == identifier {
			return index
		}
	}

	return -1
}

func (s *Store) AttachEvidence(
	identifier string,
	revision uint64,
	activityID string,
	originalName string,
	data []byte,
	guard EvidenceCommitGuard,
) (Hunt, error) {
	if !timeline.ValidAttachmentName(originalName) {
		return Hunt{}, ErrInvalidEvidence
	}

	if len(data) > MaxEvidenceSize {
		return Hunt{}, ErrEvidenceTooLarge
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return Hunt{}, ErrStoreClosed
	}

	root, err := s.openHuntRoot(identifier)

	if err != nil {
		return Hunt{}, err
	}

	defer root.Close()

	record, err := readHunt(root, identifier)

	if err != nil {
		return Hunt{}, err
	}

	if record.Revision != revision {
		return Hunt{}, ErrRevisionConflict
	}

	index := findActivity(record, activityID)

	if index < 0 {
		return Hunt{}, ErrActivityNotFound
	}

	if len(record.Activities[index].Evidence) >=
		MaxEvidencePerActivity {

		return Hunt{}, ErrInvalidEvidence
	}

	attachmentID, err := generateID()

	if err != nil {
		return Hunt{}, err
	}

	timestamp := time.Now().UTC()

	if timestamp.Before(record.Activities[index].UpdatedAt) {
		timestamp = record.Activities[index].UpdatedAt
	}

	attachment := Evidence{
		ID:           attachmentID,
		OriginalName: originalName,
		Size:         int64(len(data)),
		SHA256:       evidenceDigest(data),
		AttachedAt:   timestamp,
	}

	if err := attachment.Validate(); err != nil {
		return Hunt{}, err
	}

	record.Activities[index].Evidence = append(
		record.Activities[index].Evidence,
		attachment,
	)

	record.Activities[index].UpdatedAt = timestamp

	// Validate the proposed record before writing evidence.
	if _, err := Encode(record); err != nil {
		return Hunt{}, err
	}

	evidence, err := openCheckedDirectory(root, "evidence")

	if err != nil {
		return Hunt{}, err
	}

	defer evidence.Close()

	if err := checkEvidenceQuota(
		evidence, int64(len(data)),
	); err != nil {
		return Hunt{}, err
	}

	if err := writeExclusive(
		evidence,
		evidenceFilename(attachment.ID),
		data,
	); err != nil {
		return Hunt{}, err
	}

	if _, err := readVerifiedEvidence(
		root, attachment,
	); err != nil {
		return Hunt{}, err
	}

	var saved Hunt

	commit := func() error {
		var commitErr error

		saved, commitErr = s.updateLocked(
			record,
			"evidence_attached",
			activityID,
			0,
		)

		return commitErr
	}

	if guard != nil {
		err = guard(commit)
	} else {
		err = commit()
	}

	if err != nil {
		// Preserve completed copies when the metadata
		// commit fails. Never silently destroy evidence.
		return Hunt{}, err
	}

	return saved, nil
}

func (s *Store) ReadEvidence(
	identifier string,
	revision uint64,
	activityID string,
	attachmentID string,
) (Evidence, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return Evidence{}, nil, ErrStoreClosed
	}

	root, err := s.openHuntRoot(identifier)

	if err != nil {
		return Evidence{}, nil, err
	}

	defer root.Close()

	record, err := readHunt(root, identifier)

	if err != nil {
		return Evidence{}, nil, err
	}

	if record.Revision != revision {
		return Evidence{}, nil, ErrRevisionConflict
	}

	index := findActivity(record, activityID)

	if index < 0 {
		return Evidence{}, nil, ErrActivityNotFound
	}

	for _, attachment := range record.Activities[index].Evidence {
		if attachment.ID != attachmentID {
			continue
		}

		data, err := readVerifiedEvidence(root, attachment)

		if err != nil {
			return Evidence{}, nil, err
		}

		return attachment, data, nil
	}

	return Evidence{}, nil, ErrEvidenceNotFound
}

func (s *Store) RemoveEvidence(
	identifier string,
	revision uint64,
	activityID string,
	attachmentID string,
	guard EvidenceCommitGuard,
) (Hunt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return Hunt{}, ErrStoreClosed
	}

	record, err := s.getLocked(identifier)

	if err != nil {
		return Hunt{}, err
	}

	if record.Revision != revision {
		return Hunt{}, ErrRevisionConflict
	}

	index := findActivity(record, activityID)

	if index < 0 {
		return Hunt{}, ErrActivityNotFound
	}

	attachments := record.Activities[index].Evidence

	for attachmentIndex, attachment := range attachments {
		if attachment.ID != attachmentID {
			continue
		}

		record.Activities[index].Evidence = append(
			attachments[:attachmentIndex],
			attachments[attachmentIndex+1:]...,
		)

		timestamp := time.Now().UTC()

		if timestamp.Before(record.Activities[index].UpdatedAt) {
			timestamp = record.Activities[index].UpdatedAt
		}

		record.Activities[index].UpdatedAt = timestamp

		var saved Hunt

		commit := func() error {
			var commitErr error

			saved, commitErr = s.updateLocked(
				record,
				"evidence_removed",
				activityID,
				0,
			)

			return commitErr
		}

		if guard != nil {
			err = guard(commit)
		} else {
			err = commit()
		}

		if err != nil {
			return Hunt{}, err
		}

		// Remove the association only. Keep the evidence file
		// available for historical revision restoration.
		return saved, nil
	}

	return Hunt{}, ErrEvidenceNotFound
}
