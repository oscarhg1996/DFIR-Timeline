package incident

// InspectRecoveryByID discovers recovery candidates using
// an incident UUID instead of a caller-supplied path.
//
// The current incident does not need to be readable.
// Identifier resolution and recovery inspection are
// serialized under the same Store mutex.
func (s *Store) InspectRecoveryByID(
	identifier string,
) (RecoveryInspection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return RecoveryInspection{}, ErrStoreClosed
	}

	directory, err := s.resolveIncidentIDLocked(
		identifier,
	)

	if err != nil {
		return RecoveryInspection{}, err
	}

	return s.inspectRecoveryLocked(directory)
}

// RestoreByID explicitly restores a previously inspected
// recovery candidate using an incident UUID.
//
// Identifier resolution, recovery validation, restoration
// and retention are serialized under the Store mutex.
func (s *Store) RestoreByID(
	identifier string,
	input RestoreInput,
) (RestoreResult, RetentionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return RestoreResult{},
			RetentionResult{},
			ErrStoreClosed
	}

	directory, err := s.resolveIncidentIDLocked(
		identifier,
	)

	if err != nil {
		return RestoreResult{},
			RetentionResult{},
			err
	}

	result, err := s.restoreLocked(
		directory,
		input,
	)

	if err != nil {
		return RestoreResult{},
			RetentionResult{},
			err
	}

	maintenance := s.enforceRetentionLocked(
		directory,
		result.Record,
	)

	return result, maintenance, nil
}
