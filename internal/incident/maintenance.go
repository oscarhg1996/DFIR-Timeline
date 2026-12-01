package incident

// Update preserves the existing storage interface.
func (s *Store) Update(
	directory string,
	expectedRevision uint64,
	input UpdateInput,
) (Incident, error) {
	record, _, err := s.UpdateWithMaintenance(
		directory,
		expectedRevision,
		input,
	)

	return record, err
}

// UpdateWithMaintenance persists an incident and reports
// recovery retention separately from the save outcome.
func (s *Store) UpdateWithMaintenance(
	directory string,
	expectedRevision uint64,
	input UpdateInput,
) (Incident, RetentionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record, err := s.updateLocked(
		directory,
		expectedRevision,
		input,
	)

	if err != nil {
		return Incident{}, RetentionResult{}, err
	}

	// Unchanged submissions do not trigger maintenance.
	if record.Revision == expectedRevision {
		return record, RetentionResult{
			Skipped: true,
		}, nil
	}

	maintenance := s.enforceRetentionLocked(
		directory,
		record,
	)

	return record, maintenance, nil
}

// Restore preserves the existing restoration interface.
func (s *Store) Restore(
	directory string,
	input RestoreInput,
) (RestoreResult, error) {
	result, _, err := s.RestoreWithMaintenance(
		directory,
		input,
	)

	return result, err
}

// RestoreWithMaintenance performs explicit restoration
// and reports recovery maintenance independently.
func (s *Store) RestoreWithMaintenance(
	directory string,
	input RestoreInput,
) (RestoreResult, RetentionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	result, err := s.restoreLocked(
		directory,
		input,
	)

	if err != nil {
		return RestoreResult{}, RetentionResult{}, err
	}

	maintenance := s.enforceRetentionLocked(
		directory,
		result.Record,
	)

	return result, maintenance, nil
}
