package incident

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"regexp"
	"sort"
)

const MaxRecoveryEntries = 1000

var ErrRecoveryScanLimit = errors.New(
	"recovery directory exceeds discovery limit",
)

type RecoveryKind string

const (
	RecoveryCurrent  RecoveryKind = "current"
	RecoverySnapshot RecoveryKind = "snapshot"
	RecoveryPending  RecoveryKind = "pending"
)

var snapshotPattern = regexp.MustCompile(
	`^revision-[0-9]{6,20}\.json$`,
)

var pendingPattern = regexp.MustCompile(
	`^\.pending-[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\.json$`,
)

// RecoveryCandidate describes a discovered recovery file.
// Valid means structurally valid, not necessarily committed.
type RecoveryCandidate struct {
	Filename string       `json:"filename"`
	Kind     RecoveryKind `json:"kind"`
	Valid    bool         `json:"valid"`
	Revision uint64       `json:"revision"`
	SHA256   string       `json:"sha256,omitempty"`
	Problem  string       `json:"problem,omitempty"`
	Record   *Incident    `json:"record,omitempty"`
}

type RecoveryInspection struct {
	Current    RecoveryCandidate   `json:"current"`
	Candidates []RecoveryCandidate `json:"candidates"`
}

// InspectRecovery discovers recovery candidates without
// modifying, deleting or promoting any files.
func (s *Store) InspectRecovery(
	directory string,
) (RecoveryInspection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return RecoveryInspection{}, ErrStoreClosed
	}

	return s.inspectRecoveryLocked(directory)
}

func (s *Store) inspectRecoveryLocked(
	directory string,
) (RecoveryInspection, error) {

	if !incidentDirectoryPattern.MatchString(directory) {
		return RecoveryInspection{}, ErrInvalidIncidentDirectory
	}

	info, err := s.root.Lstat(directory)

	if err != nil {
		return RecoveryInspection{}, err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return RecoveryInspection{}, ErrInvalidIncidentDirectory
	}

	root, err := s.root.OpenRoot(directory)

	if err != nil {
		return RecoveryInspection{}, err
	}

	defer root.Close()

	identifier := directory[len(directory)-36:]

	result := RecoveryInspection{
		Current: inspectCandidate(
			root,
			"incident.json",
			RecoveryCurrent,
			identifier,
		),
		Candidates: make([]RecoveryCandidate, 0),
	}

	pending, err := scanRecoveryFiles(
		root,
		RecoveryPending,
		identifier,
	)

	if err != nil {
		return RecoveryInspection{}, err
	}

	result.Candidates = append(
		result.Candidates,
		pending...,
	)

	info, err = root.Lstat("recovery")

	if errors.Is(err, os.ErrNotExist) {
		sortRecoveryCandidates(result.Candidates)
		return result, nil
	}

	if err != nil {
		return RecoveryInspection{}, err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return RecoveryInspection{}, ErrInvalidIncidentDirectory
	}

	recoveryRoot, err := root.OpenRoot("recovery")

	if err != nil {
		return RecoveryInspection{}, err
	}

	defer recoveryRoot.Close()

	snapshots, err := scanRecoveryFiles(
		recoveryRoot,
		RecoverySnapshot,
		identifier,
	)

	if err != nil {
		return RecoveryInspection{}, err
	}

	result.Candidates = append(
		result.Candidates,
		snapshots...,
	)

	sortRecoveryCandidates(result.Candidates)

	return result, nil
}

func scanRecoveryFiles(
	root *os.Root,
	kind RecoveryKind,
	identifier string,
) ([]RecoveryCandidate, error) {
	directory, err := root.Open(".")

	if err != nil {
		return nil, err
	}

	defer directory.Close()

	entries, err := directory.ReadDir(
		MaxRecoveryEntries + 1,
	)

	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}

	if len(entries) > MaxRecoveryEntries {
		return nil, ErrRecoveryScanLimit
	}

	candidates := make([]RecoveryCandidate, 0)

	for _, entry := range entries {
		name := entry.Name()

		switch kind {
		case RecoverySnapshot:
			if !snapshotPattern.MatchString(name) {
				continue
			}

		case RecoveryPending:
			if !pendingPattern.MatchString(name) {
				continue
			}

		default:
			continue
		}

		candidates = append(
			candidates,
			inspectCandidate(
				root,
				name,
				kind,
				identifier,
			),
		)
	}

	return candidates, nil
}

func inspectCandidate(
	root *os.Root,
	name string,
	kind RecoveryKind,
	identifier string,
) RecoveryCandidate {
	result := RecoveryCandidate{
		Filename: name,
		Kind:     kind,
	}

	info, err := root.Lstat(name)

	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			result.Problem = "file_missing"
		} else {
			result.Problem = "file_unavailable"
		}

		return result
	}

	if !info.Mode().IsRegular() {
		result.Problem = "invalid_file_type"
		return result
	}

	if info.Size() > MaxIncidentFileSize {
		result.Problem = "file_too_large"
		return result
	}

	file, err := root.Open(name)

	if err != nil {
		result.Problem = "file_unavailable"
		return result
	}

	defer file.Close()

	openedInfo, err := file.Stat()

	if err != nil ||
		!openedInfo.Mode().IsRegular() ||
		!os.SameFile(info, openedInfo) {
		result.Problem = "file_changed"
		return result
	}

	data, err := io.ReadAll(
		io.LimitReader(
			file,
			MaxIncidentFileSize+1,
		),
	)

	if err != nil {
		result.Problem = "read_failed"
		return result
	}

	if len(data) > MaxIncidentFileSize {
		result.Problem = "file_too_large"
		return result
	}

	digest := sha256.Sum256(data)

	result.SHA256 = hex.EncodeToString(digest[:])

	record, err := Decode(bytes.NewReader(data))

	if err != nil {
		result.Problem = "invalid_record"
		return result
	}

	if record.ID != identifier {
		result.Problem = "incident_id_mismatch"
		return result
	}

	if kind == RecoverySnapshot &&
		name != recoveryFilename(record.Revision) {
		result.Problem = "revision_mismatch"
		return result
	}

	result.Valid = true
	result.Revision = record.Revision
	result.Record = &record

	return result
}

func sortRecoveryCandidates(
	candidates []RecoveryCandidate,
) {
	sort.Slice(candidates, func(i, j int) bool {
		first := candidates[i]
		second := candidates[j]

		if first.Valid != second.Valid {
			return first.Valid
		}

		if first.Revision != second.Revision {
			return first.Revision > second.Revision
		}

		if first.Kind != second.Kind {
			return first.Kind < second.Kind
		}

		return first.Filename < second.Filename
	})
}
