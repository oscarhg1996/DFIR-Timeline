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
