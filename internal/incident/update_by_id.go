package incident

// UpdateByID modifies an existing incident by UUID
// without approving duplicate conflicts.
func (s *Store) UpdateByID(
	identifier string,
	expectedRevision uint64,
	expectedVersion string,
	input UpdateInput,
) (VersionedIncident, RetentionResult, error) {
	return s.UpdateByIDWithApproval(
		identifier,
		expectedRevision,
		expectedVersion,
		input,
		"",
	)
}

// UpdateByIDWithApproval modifies an incident after
// validating its revision, content version and any
// supplied duplicate conflict fingerprint.
//
// The entire operation is serialized under the Store mutex.
func (s *Store) UpdateByIDWithApproval(
	identifier string,
	expectedRevision uint64,
	expectedVersion string,
	input UpdateInput,
	fingerprint string,
) (VersionedIncident, RetentionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return VersionedIncident{},
			RetentionResult{},
			ErrStoreClosed
	}

	directory, err := s.resolveIncidentIDLocked(
		identifier,
	)

	if err != nil {
		return VersionedIncident{},
			RetentionResult{},
			err
	}

	current, err := s.loadLocked(directory)

	if err != nil {
		return VersionedIncident{},
			RetentionResult{},
			ErrIncidentRecoveryRequired
	}

	return s.updateVersionedApprovedLocked(
		directory,
		current,
		expectedRevision,
		expectedVersion,
		input,
		false,
		fingerprint,
	)
}
