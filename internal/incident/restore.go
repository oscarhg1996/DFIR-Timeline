package incident

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

var (
	ErrRecoveryCandidateNotFound = errors.New(
		"valid recovery candidate not found",
	)

	ErrRecoveryCandidateChanged = errors.New(
		"recovery candidate changed since inspection",
	)

	ErrRecoveryCurrentChanged = errors.New(
		"current incident changed since inspection",
	)

	ErrRecoveryPreservationFailed = errors.New(
		"unable to preserve original incident",
	)
)

// RestoreInput identifies the selected recovery candidate
// and the previously observed current incident state.
type RestoreInput struct {
	Kind           RecoveryKind
	Filename       string
	SHA256         string
	CurrentSHA256  string
	CurrentProblem string
}

// RestoreResult describes a successfully restored incident.
type RestoreResult struct {
	Record            Incident `json:"record"`
	SourceRevision    uint64   `json:"source_revision"`
	PreservedOriginal string   `json:"preserved_original,omitempty"`
}

// Restore explicitly restores a previously inspected candidate.
// The caller must obtain investigator confirmation.
func (s *Store) Restore(
	directory string,
	input RestoreInput,
) (RestoreResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return RestoreResult{}, ErrStoreClosed
	}

	inspection, err := s.inspectRecoveryLocked(directory)

	if err != nil {
		return RestoreResult{}, err
	}

	if inspection.Current.SHA256 != input.CurrentSHA256 ||
		inspection.Current.Problem != input.CurrentProblem {
		return RestoreResult{}, ErrRecoveryCurrentChanged
	}

	var selected *RecoveryCandidate

	for index := range inspection.Candidates {
		candidate := &inspection.Candidates[index]

		if candidate.Kind == input.Kind &&
			candidate.Filename == input.Filename {
			selected = candidate
			break
		}
	}

	if selected == nil ||
		!selected.Valid ||
		selected.Record == nil {
		return RestoreResult{}, ErrRecoveryCandidateNotFound
	}

	if input.SHA256 == "" ||
		selected.SHA256 != input.SHA256 {
		return RestoreResult{}, ErrRecoveryCandidateChanged
	}

	restored := *selected.Record
	sourceRevision := restored.Revision

	highestRevision := restored.Revision
	latestTimestamp := restored.UpdatedAt

	all := append(
		[]RecoveryCandidate{inspection.Current},
		inspection.Candidates...,
	)

	for _, candidate := range all {
		if !candidate.Valid || candidate.Record == nil {
			continue
		}

		if candidate.Record.Revision > highestRevision {
			highestRevision = candidate.Record.Revision
		}

		if candidate.Record.UpdatedAt.After(latestTimestamp) {
			latestTimestamp = candidate.Record.UpdatedAt
		}
	}

	if highestRevision == ^uint64(0) {
		return RestoreResult{}, ErrRevisionExhausted
	}

	now := time.Now().UTC()

	if now.Before(latestTimestamp) {
		return RestoreResult{}, ErrInvalidTimestamp
	}

	restored.Revision = highestRevision + 1
	restored.UpdatedAt = now

	data, err := Encode(restored)

	if err != nil {
		return RestoreResult{}, err
	}

	root, err := s.root.OpenRoot(directory)

	if err != nil {
		return RestoreResult{}, err
	}

	defer root.Close()

	preserved, err := preserveOriginalIncident(
		root,
		inspection.Current,
	)

	if err != nil {
		return RestoreResult{}, fmt.Errorf(
			"%w: %w",
			ErrRecoveryPreservationFailed,
			err,
		)
	}

	if inspection.Current.Valid &&
		inspection.Current.Record != nil {
		if err := preserveRevision(
			root,
			*inspection.Current.Record,
		); err != nil {
			return RestoreResult{}, fmt.Errorf(
				"%w: %w",
				ErrIncidentWriteFailed,
				err,
			)
		}
	}

	if err := replaceIncident(root, data); err != nil {
		return RestoreResult{}, fmt.Errorf(
			"%w: %w",
			ErrIncidentWriteFailed,
			err,
		)
	}

	return RestoreResult{
		Record:            restored,
		SourceRevision:    sourceRevision,
		PreservedOriginal: preserved,
	}, nil
}

// preserveOriginalIncident retains the exact original bytes,
// including malformed JSON, before restoration.
func preserveOriginalIncident(
	root *os.Root,
	expected RecoveryCandidate,
) (string, error) {
	info, err := root.Lstat("incident.json")

	if errors.Is(err, os.ErrNotExist) &&
		expected.Problem == "file_missing" {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	if !info.Mode().IsRegular() ||
		info.Size() > MaxIncidentFileSize ||
		expected.SHA256 == "" {
		return "", ErrRecoveryPreservationFailed
	}

	file, err := root.Open("incident.json")

	if err != nil {
		return "", err
	}

	openedInfo, err := file.Stat()

	if err != nil ||
		!openedInfo.Mode().IsRegular() ||
		!os.SameFile(info, openedInfo) {
		file.Close()
		return "", ErrRecoveryCurrentChanged
	}

	data, readErr := io.ReadAll(
		io.LimitReader(
			file,
			MaxIncidentFileSize+1,
		),
	)

	closeErr := file.Close()

	if err := errors.Join(readErr, closeErr); err != nil {
		return "", err
	}

	if len(data) > MaxIncidentFileSize {
		return "", ErrIncidentTooLarge
	}

	digest := sha256.Sum256(data)
	hash := hex.EncodeToString(digest[:])

	if hash != expected.SHA256 {
		return "", ErrRecoveryCurrentChanged
	}

	identifier, err := generateIncidentID()

	if err != nil {
		return "", err
	}

	name := "preserved-original-" +
		identifier + ".json"

	if err := writeExclusive(
		root,
		name,
		data,
	); err != nil {
		return "", err
	}

	return name, nil
}
