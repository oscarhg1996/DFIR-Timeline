package incident

import (
	"os"
)

const MaxRecoverySnapshots = 5

// RetentionResult describes maintenance performed after a save.
// A maintenance warning does not invalidate a successful save.
type RetentionResult struct {
	Removed  int    `json:"removed"`
	Retained int    `json:"retained"`
	Skipped  bool   `json:"skipped"`
	Warning  string `json:"warning,omitempty"`
}

func retentionWarning(message string) RetentionResult {
	return RetentionResult{
		Skipped: true,
		Warning: message,
	}
}

// sameIncidentRecord compares validated incident records.
func sameIncidentRecord(first, second Incident) bool {
	return first.ID == second.ID &&
		first.SchemaVersion == second.SchemaVersion &&
		first.Revision == second.Revision &&
		first.Metadata == second.Metadata &&
		first.Settings == second.Settings &&
		first.CreatedAt.Equal(second.CreatedAt) &&
		first.UpdatedAt.Equal(second.UpdatedAt)
}

// enforceRetentionLocked removes eligible older snapshots.
// The caller must hold the Store mutex.
func (s *Store) enforceRetentionLocked(
	directory string,
	expected Incident,
) RetentionResult {
	if !incidentDirectoryPattern.MatchString(directory) {
		return retentionWarning("invalid incident directory")
	}

	info, err := s.root.Lstat(directory)

	if err != nil || !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return retentionWarning("incident directory unavailable")
	}

	root, err := s.root.OpenRoot(directory)

	if err != nil {
		return retentionWarning("unable to open incident directory")
	}

	defer root.Close()

	identifier := directory[len(directory)-36:]

	current := inspectCandidate(
		root,
		"incident.json",
		RecoveryCurrent,
		identifier,
	)

	if !current.Valid || current.Record == nil ||
		!sameIncidentRecord(*current.Record, expected) {
		return retentionWarning("authoritative incident validation failed")
	}

	pending, err := scanRecoveryFiles(
		root,
		RecoveryPending,
		identifier,
	)

	if err != nil {
		return retentionWarning("unable to inspect pending saves")
	}

	// Preserve all recovery points while an interrupted
	// save remains unresolved.
	if len(pending) > 0 {
		return retentionWarning("unresolved pending saves exist")
	}

	info, err = root.Lstat("recovery")

	if err != nil || !info.IsDir() ||
		info.Mode()&os.ModeSymlink != 0 {
		return retentionWarning("recovery directory unavailable")
	}

	recoveryRoot, err := root.OpenRoot("recovery")

	if err != nil {
		return retentionWarning("unable to open recovery directory")
	}

	defer recoveryRoot.Close()

	candidates, err := scanRecoveryFiles(
		recoveryRoot,
		RecoverySnapshot,
		identifier,
	)

	if err != nil {
		return retentionWarning("unable to inspect recovery snapshots")
	}

	eligible := make([]RecoveryCandidate, 0)

	for _, candidate := range candidates {
		// Invalid snapshots are never automatically deleted.
		if !candidate.Valid || candidate.Record == nil {
			continue
		}

		if candidate.Revision >= current.Revision {
			return retentionWarning("unexpected recovery revision")
		}

		eligible = append(eligible, candidate)
	}

	sortRecoveryCandidates(eligible)

	result := RetentionResult{
		Retained: len(eligible),
	}

	if len(eligible) <= MaxRecoverySnapshots {
		return result
	}

	// Oldest snapshots are removed first.
	for index := len(eligible) - 1; index >= MaxRecoverySnapshots; index-- {
		candidate := eligible[index]

		// Revalidate the authoritative record before deletion.
		latest := inspectCandidate(
			root,
			"incident.json",
			RecoveryCurrent,
			identifier,
		)

		if !latest.Valid || latest.SHA256 != current.SHA256 {
			result.Warning = "authoritative incident changed"
			result.Skipped = true
			return result
		}

		// Revalidate each snapshot immediately before deletion.
		checked := inspectCandidate(
			recoveryRoot,
			candidate.Filename,
			RecoverySnapshot,
			identifier,
		)

		if !checked.Valid ||
			checked.SHA256 != candidate.SHA256 {
			result.Warning = "recovery snapshot changed"
			result.Skipped = true
			return result
		}

		if err := recoveryRoot.Remove(candidate.Filename); err != nil {
			result.Warning = "unable to remove older recovery snapshot"
			result.Skipped = true
			return result
		}

		result.Removed++
		result.Retained--
	}

	return result
}
