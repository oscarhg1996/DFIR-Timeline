package incident

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// UpdateDuplicateFingerprint binds duplicate approval
// to an existing incident, its authoritative version,
// the proposed metadata and the conflicting records.
func UpdateDuplicateFingerprint(
	current Incident,
	updated Incident,
	matches []DuplicateMatch,
) (string, error) {
	currentVersion, err := RecordVersion(current)
	if err != nil {
		return "", err
	}

	proposedFingerprint, err := DuplicateFingerprint(
		updated,
		matches,
	)

	if err != nil {
		return "", err
	}

	payload := struct {
		Purpose             string
		IncidentID          string
		CurrentVersion      string
		ProposedFingerprint string
	}{
		Purpose:             "incident-update-duplicate-v1",
		IncidentID:          current.ID,
		CurrentVersion:      currentVersion,
		ProposedFingerprint: proposedFingerprint,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	digest := sha256.Sum256(data)

	return hex.EncodeToString(digest[:]), nil
}

// validateUpdateApprovalLocked validates the currently
// observed conflict set against the supplied approval.
//
// The caller must hold the Store mutex.
func (s *Store) validateUpdateApprovalLocked(
	current Incident,
	updated Incident,
	fingerprint string,
) error {
	err := s.checkUpdateDuplicatesLocked(
		current,
		updated,
	)

	if err == nil {
		if fingerprint != "" {
			return &DuplicateError{}
		}

		return nil
	}

	var duplicate *DuplicateError

	if !errors.As(err, &duplicate) {
		return err
	}

	expected, err := UpdateDuplicateFingerprint(
		current,
		updated,
		duplicate.Matches,
	)

	if err != nil {
		return err
	}

	if fingerprint == expected {
		return nil
	}

	duplicate.Fingerprint = expected

	return duplicate
}
