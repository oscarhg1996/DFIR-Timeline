package server

import (
	"errors"
	"time"
)

var (
	errRecoveryUnavailable = errors.New(
		"session recovery unavailable",
	)

	errRecoveryBusy = errors.New(
		"session recovery already processing",
	)

	errIncorrectRecoveryPIN = errors.New(
		"incorrect recovery PIN",
	)
)

// recoveryAllowedLocked checks whether a new session
// may be issued. The session mutex must be held.
func (s *sessionManager) recoveryAllowedLocked(
	now time.Time,
) bool {
	if s.closed {
		return false
	}

	if s.launchToken != "" &&
		now.Before(s.launchExpiresAt) {
		return false
	}

	if s.sessionToken != "" &&
		now.Before(
			s.sessionCreatedAt.Add(sessionMaxLifetime),
		) &&
		now.Before(
			s.sessionLastUsed.Add(sessionIdleTimeout),
		) {
		return false
	}

	return true
}

func (s *sessionManager) recoverSession(
	verify func() (bool, error),
) (string, error) {
	// Prevent overlapping expensive PIN verification.
	// This is not a failed-attempt lockout.
	if !s.recoveryMu.TryLock() {
		return "", errRecoveryBusy
	}

	defer s.recoveryMu.Unlock()

	s.mu.Lock()

	allowed := s.recoveryAllowedLocked(s.now())

	s.mu.Unlock()

	if !allowed {
		return "", errRecoveryUnavailable
	}

	valid, err := verify()

	if err != nil {
		return "", err
	}

	if !valid {
		return "", errIncorrectRecoveryPIN
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()

	// Recheck after verification to prevent issuing
	// credentials after shutdown or another login.
	if !s.recoveryAllowedLocked(now) {
		return "", errRecoveryUnavailable
	}

	token, err := generateToken()

	if err != nil {
		return "", err
	}

	s.launchToken = ""
	s.launchExpiresAt = time.Time{}

	s.sessionToken = token
	s.sessionCreatedAt = now
	s.sessionLastUsed = now

	return token, nil
}

// revokeMatchingSession invalidates only the session
// associated with a failed response.
func (s *sessionManager) revokeMatchingSession(
	token string,
) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !tokensMatch(s.sessionToken, token) {
		return
	}

	s.sessionToken = ""
	s.sessionCreatedAt = time.Time{}
	s.sessionLastUsed = time.Time{}
}
