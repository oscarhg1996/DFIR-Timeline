package server

import (
	"errors"
	"sync"
	"time"
)

const (
	launchTokenLifetime = 2 * time.Minute
	sessionIdleTimeout  = 60 * time.Minute
	sessionMaxLifetime  = 24 * time.Hour
)

var errInvalidLaunchToken = errors.New("invalid or expired launch token")

// sessionManager manages one application instance's
// launch credential and authorized session.
type sessionManager struct {
	mu         sync.Mutex
	recoveryMu sync.Mutex
	closed     bool

	launchToken     string
	launchExpiresAt time.Time

	sessionToken     string
	sessionCreatedAt time.Time
	sessionLastUsed  time.Time

	now func() time.Time
}

// newSessionManager initializes a new launch credential.
func newSessionManager() (*sessionManager, error) {
	token, err := generateToken()
	if err != nil {
		return nil, err
	}

	now := time.Now()

	return &sessionManager{
		launchToken:     token,
		launchExpiresAt: now.Add(launchTokenLifetime),
		now:             time.Now,
	}, nil
}

// exchangeLaunchToken consumes a valid launch token
// and establishes a new authorized session.
func (s *sessionManager) exchangeLaunchToken(
	supplied string,
) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()

	if s.closed || !now.Before(s.launchExpiresAt) {
		s.launchToken = ""
		return "", errInvalidLaunchToken
	}

	if !tokensMatch(s.launchToken, supplied) {
		return "", errInvalidLaunchToken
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

// validateSession checks the session credential
// and refreshes its last-used timestamp.
func (s *sessionManager) validateSession(
	supplied string,
) bool {
	return s.validateSessionWithActivity(supplied, true)
}

// verifySession validates a session without extending
// its inactivity deadline.
func (s *sessionManager) verifySession(
	supplied string,
) bool {
	return s.validateSessionWithActivity(supplied, false)
}

func (s *sessionManager) validateSessionWithActivity(
	supplied string,
	recordActivity bool,
) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.validateSessionLocked(
		supplied, recordActivity,
	)
}

// The caller must hold the session mutex.
func (s *sessionManager) validateSessionLocked(
	supplied string,
	recordActivity bool,
) bool {
	now := s.now()

	if s.closed || s.sessionToken == "" {
		return false
	}

	if !now.Before(
		s.sessionCreatedAt.Add(sessionMaxLifetime),
	) || !now.Before(
		s.sessionLastUsed.Add(sessionIdleTimeout),
	) {
		s.sessionToken = ""
		s.sessionCreatedAt = time.Time{}
		s.sessionLastUsed = time.Time{}

		return false
	}

	if !tokensMatch(s.sessionToken, supplied) {
		return false
	}

	if recordActivity {
		s.sessionLastUsed = now
	}

	return true
}

// revokeSession invalidates all credentials.
func (s *sessionManager) revokeSession() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.launchToken = ""
	s.launchExpiresAt = time.Time{}

	s.sessionToken = ""
	s.sessionCreatedAt = time.Time{}
	s.sessionLastUsed = time.Time{}
}

// shutdown permanently disables new session issuance.
func (s *sessionManager) shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = true

	s.launchToken = ""
	s.launchExpiresAt = time.Time{}

	s.sessionToken = ""
	s.sessionCreatedAt = time.Time{}
	s.sessionLastUsed = time.Time{}
}
