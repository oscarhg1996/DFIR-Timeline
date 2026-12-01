package server

import (
	"context"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

// commitEvidence serializes the final timeline persistence
// operation against session revocation and shutdown.
//
// Upload staging and evidence copying occur outside this
// session lock.
func (s *sessionManager) commitEvidence(
	ctx context.Context,
	token string,
	commit func() error,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	if !s.validateSessionLocked(token, false) {
		return incident.ErrEvidenceAccessExpired
	}

	return commit()
}
