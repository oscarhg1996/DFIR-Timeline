package incident

import (
	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
)

// OpenHuntStore opens independent hunt storage within
// the approved investigation root.
//
// The caller owns the returned store and must close it.
func (s *Store) OpenHuntStore() (*hunt.Store, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrStoreClosed
	}

	return hunt.OpenWithin(s.root)
}
