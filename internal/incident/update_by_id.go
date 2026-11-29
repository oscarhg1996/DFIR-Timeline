package incident

// UpdateByID modifies an existing incident identified by UUID.
//
// Identifier resolution, version verification, duplicate
// validation, persistence and maintenance are serialized
// under the same Store mutex.
func (s *Store) UpdateByID(
	identifier string,
	expectedRevision uint64,
	expectedVersion string,
	input UpdateInput,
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

	return s.updateVersionedLoadedLocked(
		directory,
		current,
		expectedRevision,
		expectedVersion,
		input,
		false,
	)
}
