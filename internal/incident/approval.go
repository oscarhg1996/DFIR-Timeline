package incident

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// DuplicateFingerprint binds confirmation to the proposed
// metadata, settings and specific conflicting investigations.
//
// Generated incident identifiers and timestamps are excluded
// so a retried creation request can reproduce the fingerprint.
func DuplicateFingerprint(
	record Incident,
	matches []DuplicateMatch,
) (string, error) {
	if err := record.Validate(); err != nil {
		return "", err
	}

	ordered := append([]DuplicateMatch(nil), matches...)

	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].IncidentID < ordered[j].IncidentID
	})

	payload := struct {
		Purpose  string
		Metadata Metadata
		Settings Settings
		Matches  []DuplicateMatch
	}{
		Purpose:  "incident-create-duplicate-v1",
		Metadata: record.Metadata,
		Settings: record.Settings,
		Matches:  ordered,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	digest := sha256.Sum256(data)

	return hex.EncodeToString(digest[:]), nil
}
