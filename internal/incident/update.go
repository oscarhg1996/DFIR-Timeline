package incident

import (
	"fmt"
	"os"
	"time"
)

// Update validates and persists an incident modification.
//
// The expected revision must match the authoritative
// revision currently stored on disk.
func (s *Store) updateLocked(
	directory string,
	expectedRevision uint64,
	input UpdateInput,
) (Incident, error) {
	return s.updateWithDuplicateLocked(
		directory, expectedRevision, input, false,
	)
}

func (s *Store) updateWithDuplicateLocked(
	directory string,
	expectedRevision uint64,
	input UpdateInput,
	allowDuplicate bool,
) (Incident, error) {

	if s.closed {
		return Incident{}, ErrStoreClosed
	}

	current, err := s.loadLocked(directory)

	if err != nil {
		return Incident{}, err
	}

	return s.updateLoadedLocked(
		directory,
		current,
		expectedRevision,
		input,
		allowDuplicate,
	)
}

// updateLoadedLocked prepares and persists an update using
// the record already loaded by the caller.
//
// The caller must hold the Store mutex.
func (s *Store) updateLoadedLocked(
	directory string,
	current Incident,
	expectedRevision uint64,
	input UpdateInput,
	allowDuplicate bool,
) (Incident, error) {
	return s.updateLoadedWithApprovalLocked(
		directory,
		current,
		expectedRevision,
		input,
		allowDuplicate,
		"",
	)
}

func (s *Store) updateLoadedWithApprovalLocked(
	directory string,
	current Incident,
	expectedRevision uint64,
	input UpdateInput,
	allowDuplicate bool,
	fingerprint string,
) (Incident, error) {
	updated, err := prepareUpdate(
		current,
		expectedRevision,
		input,
		time.Now(),
	)

	if err != nil {
		return Incident{}, err
	}

	// Do not write another revision when nothing changed.
	if updated.Revision == current.Revision {
		if fingerprint != "" {
			return Incident{}, &DuplicateError{}
		}

		return current, nil
	}

	if !allowDuplicate {
		if err := s.validateUpdateApprovalLocked(
			current,
			updated,
			fingerprint,
		); err != nil {
			return Incident{}, err
		}
	}

	data, err := Encode(updated)

	if err != nil {
		return Incident{}, err
	}

	info, err := s.root.Lstat(directory)

	if err != nil {
		return Incident{}, err
	}

	if !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return Incident{}, ErrInvalidIncidentDirectory
	}

	incidentRoot, err := s.root.OpenRoot(directory)

	if err != nil {
		return Incident{}, err
	}

	defer incidentRoot.Close()

	if err := preserveRevision(
		incidentRoot,
		current,
	); err != nil {
		return Incident{}, fmt.Errorf(
			"%w: %w",
			ErrIncidentWriteFailed,
			err,
		)
	}

	if err := replaceIncident(
		incidentRoot,
		data,
	); err != nil {
		return Incident{}, fmt.Errorf(
			"%w: %w",
			ErrIncidentWriteFailed,
			err,
		)
	}

	return updated, nil
}
