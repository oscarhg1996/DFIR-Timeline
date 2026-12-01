package incident

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

var (
	ErrEvidenceWriteFailed      = errors.New("evidence could not be stored")
	ErrEvidenceTooLarge         = errors.New("evidence exceeds file size limit")
	ErrEvidenceDirectoryInvalid = errors.New("evidence directory is invalid")
)

func openCheckedDirectory(
	root *os.Root,
	name string,
) (*os.Root, error) {
	info, err := root.Lstat(name)

	if err != nil {
		return nil, errors.Join(ErrEvidenceDirectoryInvalid, err)
	}

	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrEvidenceDirectoryInvalid
	}

	opened, err := root.OpenRoot(name)

	if err != nil {
		return nil, errors.Join(ErrEvidenceDirectoryInvalid, err)
	}

	actual, err := opened.Stat(".")

	if err != nil || !os.SameFile(info, actual) {
		opened.Close()
		return nil, ErrEvidenceDirectoryInvalid
	}

	return opened, nil
}

func openEvidenceRoot(root *os.Root) (*os.Root, error) {
	return openCheckedDirectory(root, "evidence")
}

func copyEvidence(
	root *os.Root,
	originalName string,
	source io.Reader,
) (
	attachment timeline.Attachment,
	resultErr error,
) {
	if !timeline.ValidAttachmentName(originalName) || source == nil {
		return timeline.Attachment{}, timeline.ErrInvalidAttachment
	}

	evidence, err := openEvidenceRoot(root)

	if err != nil {
		return timeline.Attachment{}, err
	}

	defer evidence.Close()

	id, err := generateIncidentID()

	if err != nil {
		return timeline.Attachment{}, errors.Join(ErrEvidenceWriteFailed, err)
	}

	if err := evidence.Mkdir(id, 0700); err != nil {
		return timeline.Attachment{}, errors.Join(ErrEvidenceWriteFailed, err)
	}

	committed := false

	defer func() {
		if !committed {
			resultErr = errors.Join(resultErr, evidence.Remove(id))
		}
	}()

	attachmentRoot, err := openCheckedDirectory(evidence, id)

	if err != nil {
		return timeline.Attachment{}, err
	}

	defer attachmentRoot.Close()

	file, err := attachmentRoot.OpenFile(
		originalName,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0600,
	)

	if err != nil {
		return timeline.Attachment{}, errors.Join(ErrEvidenceWriteFailed, err)
	}

	defer func() {
		if !committed {
			resultErr = errors.Join(
				resultErr,
				attachmentRoot.Remove(originalName),
			)
		}
	}()

	digest := sha256.New()

	size, copyErr := io.Copy(
		io.MultiWriter(file, digest),
		io.LimitReader(source, int64(timeline.MaxAttachmentSize)+1),
	)

	if copyErr == nil && size > int64(timeline.MaxAttachmentSize) {
		copyErr = ErrEvidenceTooLarge
	}

	var syncErr error

	if copyErr == nil {
		syncErr = file.Sync()
	}

	closeErr := file.Close()

	if err := errors.Join(copyErr, syncErr, closeErr); err != nil {
		return timeline.Attachment{}, errors.Join(ErrEvidenceWriteFailed, err)
	}

	attachment = timeline.Attachment{
		ID:           id,
		OriginalName: originalName,
		Size:         size,
		SHA256:       hex.EncodeToString(digest.Sum(nil)),
	}

	if err := attachment.Validate(); err != nil {
		return timeline.Attachment{}, err
	}

	committed = true

	return attachment, nil
}

func verifyEvidence(
	root *os.Root,
	attachment timeline.Attachment,
) error {
	return withVerifiedEvidenceFile(root, attachment, nil)
}

// Keep the verified file and its containing roots open
// until the authorized operation has completed.
func withVerifiedEvidenceFile(
	root *os.Root,
	attachment timeline.Attachment,
	action func(*os.File) error,
) error {
	if err := attachment.Validate(); err != nil {
		return err
	}

	evidence, err := openEvidenceRoot(root)

	if err != nil {
		return err
	}

	defer evidence.Close()

	attachmentRoot, err := openCheckedDirectory(
		evidence, attachment.ID,
	)

	if err != nil {
		return err
	}

	defer attachmentRoot.Close()

	info, err := attachmentRoot.Lstat(attachment.OriginalName)

	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() || info.Size() != attachment.Size {
		return timeline.ErrInvalidAttachment
	}

	file, err := attachmentRoot.Open(attachment.OriginalName)

	if err != nil {
		return err
	}

	defer file.Close()

	opened, err := file.Stat()

	if err != nil ||
		!opened.Mode().IsRegular() ||
		!os.SameFile(info, opened) {
		return timeline.ErrInvalidAttachment
	}

	digest := sha256.New()

	size, err := io.Copy(
		digest,
		io.LimitReader(file, attachment.Size+1),
	)

	if err != nil {
		return err
	}

	if size != attachment.Size ||
		hex.EncodeToString(digest.Sum(nil)) != attachment.SHA256 {
		return timeline.ErrInvalidAttachment
	}

	finalInfo, err := file.Stat()

	if err != nil ||
		!finalInfo.Mode().IsRegular() ||
		!os.SameFile(opened, finalInfo) ||
		finalInfo.Size() != attachment.Size ||
		!finalInfo.ModTime().Equal(opened.ModTime()) {
		return timeline.ErrInvalidAttachment
	}

	if action != nil {
		return action(file)
	}

	return nil
}
