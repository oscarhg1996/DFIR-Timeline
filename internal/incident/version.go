package incident

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

var ErrRecordVersionConflict = errors.New(
	"incident record version conflict",
)

type VersionedIncident struct {
	Record       Incident `json:"record"`
	VersionToken string   `json:"version_token"`
}

// RecordVersion calculates a content-derived version token.
func RecordVersion(record Incident) (string, error) {
	data, err := Encode(record)

	if err != nil {
		return "", err
	}

	digest := sha256.Sum256(data)

	return hex.EncodeToString(digest[:]), nil
}

func versionedIncident(
	record Incident,
) (VersionedIncident, error) {
	token, err := RecordVersion(record)

	if err != nil {
		return VersionedIncident{}, err
	}

	return VersionedIncident{
		Record:       record,
		VersionToken: token,
	}, nil
}

// LoadVersioned retrieves an incident and its version token.
func (s *Store) LoadVersioned(
	directory string,
) (VersionedIncident, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return VersionedIncident{}, ErrStoreClosed
	}

	record, err := s.loadLocked(directory)

	if err != nil {
		return VersionedIncident{}, err
	}

	return versionedIncident(record)
}

// UpdateVersioned requires both the revision and
// content-derived version token to match.
func (s *Store) UpdateVersioned(
	directory string,
	expectedRevision uint64,
	expectedVersion string,
	input UpdateInput,
) (VersionedIncident, RetentionResult, error) {
	return s.UpdateVersionedWithApproval(
		directory,
		expectedRevision,
		expectedVersion,
		input,
		false,
	)
}

// UpdateVersionedWithApproval permits explicitly approved
// metadata conflicts without bypassing version validation.
func (s *Store) UpdateVersionedWithApproval(
	directory string,
	expectedRevision uint64,
	expectedVersion string,
	input UpdateInput,
	allowDuplicate bool,
) (VersionedIncident, RetentionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return VersionedIncident{}, RetentionResult{},
			ErrStoreClosed
	}

	current, err := s.loadLocked(directory)

	if err != nil {
		return VersionedIncident{}, RetentionResult{}, err
	}

	return s.updateVersionedLoadedLocked(
		directory,
		current,
		expectedRevision,
		expectedVersion,
		input,
		allowDuplicate,
	)
}

// updateVersionedLoadedLocked validates the loaded record
// and persists the update without loading it a second time.
//
// The caller must hold the Store mutex.
func (s *Store) updateVersionedLoadedLocked(
	directory string,
	current Incident,
	expectedRevision uint64,
	expectedVersion string,
	input UpdateInput,
	allowDuplicate bool,
) (VersionedIncident, RetentionResult, error) {
	return s.updateVersionedApprovedLocked(
		directory,
		current,
		expectedRevision,
		expectedVersion,
		input,
		allowDuplicate,
		"",
	)
}

func (s *Store) updateVersionedApprovedLocked(
	directory string,
	current Incident,
	expectedRevision uint64,
	expectedVersion string,
	input UpdateInput,
	allowDuplicate bool,
	fingerprint string,
) (VersionedIncident, RetentionResult, error) {
	if current.Revision != expectedRevision {
		return VersionedIncident{}, RetentionResult{},
			&RevisionConflictError{
				Expected: expectedRevision,
				Current:  current.Revision,
			}
	}

	currentVersion, err := RecordVersion(current)

	if err != nil {
		return VersionedIncident{}, RetentionResult{}, err
	}

	if expectedVersion == "" ||
		expectedVersion != currentVersion {
		return VersionedIncident{}, RetentionResult{},
			ErrRecordVersionConflict
	}

	record, err := s.updateLoadedWithApprovalLocked(
		directory,
		current,
		expectedRevision,
		input,
		allowDuplicate,
		fingerprint,
	)

	if err != nil {
		return VersionedIncident{}, RetentionResult{}, err
	}

	result, err := versionedIncident(record)

	if err != nil {
		return VersionedIncident{}, RetentionResult{}, err
	}

	if record.Revision == expectedRevision {
		return result, RetentionResult{
			Skipped: true,
		}, nil
	}

	maintenance := s.enforceRetentionLocked(
		directory,
		record,
	)

	return result, maintenance, nil
}
