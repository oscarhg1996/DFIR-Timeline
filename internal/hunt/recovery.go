package hunt

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"time"
)

const MaxRecoverySnapshots = 5
const MaxRecoveryEntries = 1000

var (
	ErrRecoveryConflict = errors.New("hunt recovery snapshot conflict")
	ErrRecoveryNotFound = errors.New("hunt recovery snapshot not found")
)

var recoveryPattern = regexp.MustCompile(
	`^revision-[0-9]{6,20}\.json$`,
)

var pendingPattern = regexp.MustCompile(
	`^\.pending-[0-9a-f-]{36}\.json$`,
)

type RecoverySnapshot struct {
	Revision uint64    `json:"revision"`
	SavedAt  time.Time `json:"saved_at"`
	SHA256   string    `json:"sha256"`
	Valid    bool      `json:"valid"`
	Filename string    `json:"filename"`
}

func recoveryFilename(revision uint64) string {
	return fmt.Sprintf("revision-%06d.json", revision)
}

func openCheckedDirectory(
	root *os.Root,
	name string,
) (*os.Root, error) {
	info, err := root.Lstat(name)

	if err != nil {
		return nil, err
	}

	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, ErrInvalidStorage
	}

	opened, err := root.OpenRoot(name)

	if err != nil {
		return nil, err
	}

	actual, err := opened.Stat(".")

	if err != nil || !os.SameFile(info, actual) {
		opened.Close()
		return nil, ErrInvalidStorage
	}

	return opened, nil
}

func readRecoveryFile(
	root *os.Root,
	name string,
	identifier string,
) (Hunt, string, error) {
	info, err := root.Lstat(name)

	if err != nil {
		return Hunt{}, "", err
	}

	if !info.Mode().IsRegular() ||
		info.Size() > MaxHuntFileSize {
		return Hunt{}, "", ErrInvalidStorage
	}

	file, err := root.Open(name)

	if err != nil {
		return Hunt{}, "", err
	}

	defer file.Close()

	actual, err := file.Stat()

	if err != nil ||
		!actual.Mode().IsRegular() ||
		!os.SameFile(info, actual) {
		return Hunt{}, "", ErrInvalidStorage
	}

	data, err := io.ReadAll(
		io.LimitReader(file, MaxHuntFileSize+1),
	)

	if err != nil {
		return Hunt{}, "", err
	}

	if len(data) > MaxHuntFileSize {
		return Hunt{}, "", ErrHuntTooLarge
	}

	record, err := Decode(bytes.NewReader(data))

	if err != nil {
		return Hunt{}, "", err
	}

	if record.ID != identifier {
		return Hunt{}, "", ErrRecoveryConflict
	}

	digest := sha256.Sum256(data)

	return record, hex.EncodeToString(digest[:]), nil
}

func preserveRevision(root *os.Root, record Hunt) error {
	recovery, err := openCheckedDirectory(root, "recovery")

	if err != nil {
		return err
	}

	defer recovery.Close()

	data, err := Encode(record)

	if err != nil {
		return err
	}

	name := recoveryFilename(record.Revision)

	err = writeExclusive(recovery, name, data)

	if err == nil {
		return nil
	}

	if !errors.Is(err, os.ErrExist) {
		return err
	}

	_, digest, err := readRecoveryFile(
		recovery, name, record.ID,
	)

	expected := sha256.Sum256(data)

	if err != nil ||
		digest != hex.EncodeToString(expected[:]) {
		return ErrRecoveryConflict
	}

	return nil
}

func scanRecovery(
	root *os.Root,
	identifier string,
) ([]RecoverySnapshot, error) {
	directory, err := root.Open(".")

	if err != nil {
		return nil, err
	}

	defer directory.Close()

	entries, err := directory.ReadDir(MaxRecoveryEntries + 1)

	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}

	if len(entries) > MaxRecoveryEntries {
		return nil, ErrInvalidStorage
	}

	results := make([]RecoverySnapshot, 0)

	for _, entry := range entries {
		name := entry.Name()

		if !recoveryPattern.MatchString(name) {
			continue
		}

		snapshot := RecoverySnapshot{
			Filename: name,
		}

		record, digest, err := readRecoveryFile(
			root, name, identifier,
		)

		if err == nil &&
			name == recoveryFilename(record.Revision) {
			snapshot.Valid = true
			snapshot.Revision = record.Revision
			snapshot.SavedAt = record.UpdatedAt
			snapshot.SHA256 = digest
		}

		results = append(results, snapshot)
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Revision == results[j].Revision {
			return results[i].Filename < results[j].Filename
		}

		return results[i].Revision > results[j].Revision
	})

	return results, nil
}

func enforceRecoveryRetention(
	root *os.Root,
	record Hunt,
) error {
	// Do not remove recovery points while an interrupted
	// save is present.
	directory, err := root.Open(".")

	if err != nil {
		return err
	}

	entries, readErr := directory.ReadDir(MaxRecoveryEntries + 1)
	directory.Close()

	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return readErr
	}

	if len(entries) > MaxRecoveryEntries {
		return ErrInvalidStorage
	}

	for _, entry := range entries {
		if pendingPattern.MatchString(entry.Name()) {
			return ErrRecoveryConflict
		}
	}

	current, currentDigest, err := readRecoveryFile(
		root, "hunt.json", record.ID,
	)

	if err != nil || current.Revision != record.Revision {
		return ErrRecoveryConflict
	}

	recovery, err := openCheckedDirectory(root, "recovery")

	if err != nil {
		return err
	}

	defer recovery.Close()

	snapshots, err := scanRecovery(recovery, record.ID)

	if err != nil {
		return err
	}

	eligible := make([]RecoverySnapshot, 0)

	for _, snapshot := range snapshots {
		if !snapshot.Valid {
			// Never automatically remove invalid snapshots.
			continue
		}

		if snapshot.Revision >= record.Revision {
			return ErrRecoveryConflict
		}

		eligible = append(eligible, snapshot)
	}

	for index := len(eligible) - 1; index >= MaxRecoverySnapshots; index-- {

		snapshot := eligible[index]

		_, latestDigest, err := readRecoveryFile(
			root, "hunt.json", record.ID,
		)

		if err != nil || latestDigest != currentDigest {
			return ErrRecoveryConflict
		}

		_, digest, err := readRecoveryFile(
			recovery, snapshot.Filename, record.ID,
		)

		if err != nil || digest != snapshot.SHA256 {
			return ErrRecoveryConflict
		}

		if err := recovery.Remove(snapshot.Filename); err != nil {
			return err
		}
	}

	return nil
}

func (s *Store) ListRecovery(
	identifier string,
) ([]RecoverySnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrStoreClosed
	}

	root, err := s.openHuntRoot(identifier)

	if err != nil {
		return nil, err
	}

	defer root.Close()

	recovery, err := openCheckedDirectory(root, "recovery")

	if err != nil {
		return nil, err
	}

	defer recovery.Close()

	return scanRecovery(recovery, identifier)
}

func (s *Store) RestoreRevision(
	identifier string,
	expectedRevision uint64,
	targetRevision uint64,
	expectedSHA256 string, guards ...EvidenceCommitGuard,
) (Hunt, error) {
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

	current, err := readHunt(root, identifier)

	if err != nil {
		return Hunt{}, err
	}

	if current.Revision != expectedRevision {
		return Hunt{}, ErrRevisionConflict
	}

	if targetRevision == 0 ||
		targetRevision >= current.Revision {
		return Hunt{}, ErrRecoveryNotFound
	}

	recovery, err := openCheckedDirectory(root, "recovery")

	if err != nil {
		return Hunt{}, err
	}

	defer recovery.Close()

	restored, digest, err := readRecoveryFile(
		recovery,
		recoveryFilename(targetRevision),
		identifier,
	)

	if errors.Is(err, os.ErrNotExist) {
		return Hunt{}, ErrRecoveryNotFound
	}

	if err != nil {
		return Hunt{}, err
	}

	if restored.Revision != targetRevision ||
		expectedSHA256 == "" ||
		digest != expectedSHA256 {
		return Hunt{}, ErrRecoveryConflict
	}

	for _, activity := range restored.Activities {
		for _, attachment := range activity.Evidence {
			if _, err := readVerifiedEvidence(
				root, attachment,
			); err != nil {
				return Hunt{}, ErrEvidenceIntegrity
			}
		}
	}

	restored.Revision = current.Revision
	restored.Metadata.Investigator =
		current.Metadata.Investigator

	var saved Hunt

	err = runCommitGuard(guards, func() error {
		var commitErr error

		saved, commitErr = s.updateLocked(
			restored, "revision_restored", "",
			targetRevision,
		)

		return commitErr
	})

	if err != nil {
		return Hunt{}, err
	}

	return saved, nil
}

// PendingSaveCount reports retained interrupted save files.
// It does not modify or remove any recovery material.
func (s *Store) PendingSaveCount(identifier string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return 0, ErrStoreClosed
	}

	root, err := s.openHuntRoot(identifier)
	if err != nil {
		return 0, err
	}
	defer root.Close()

	directory, err := root.Open(".")
	if err != nil {
		return 0, err
	}
	defer directory.Close()

	count := 0

	for {
		entries, readErr := directory.ReadDir(128)

		for _, entry := range entries {
			if pendingPattern.MatchString(entry.Name()) {
				count++
			}
		}

		if errors.Is(readErr, io.EOF) {
			return count, nil
		}

		if readErr != nil {
			return 0, readErr
		}
	}
}
