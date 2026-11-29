package server

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// newTestSessionManager provides a controllable clock
// for deterministic expiration testing.
func newTestSessionManager(
	t *testing.T,
) (*sessionManager, *time.Time) {
	t.Helper()

	manager, err := newSessionManager()
	if err != nil {
		t.Fatal("session manager initialization failed")
	}

	now := time.Now()

	manager.now = func() time.Time {
		return now
	}

	manager.launchExpiresAt = now.Add(launchTokenLifetime)

	return manager, &now
}

func TestSessionManagerInitialization(t *testing.T) {
	manager, _ := newTestSessionManager(t)

	if len(manager.launchToken) != encodedTokenLength {
		t.Error("invalid launch token length")
	}

	if manager.launchExpiresAt.IsZero() {
		t.Error("launch token expiration was not initialized")
	}

	if manager.sessionToken != "" {
		t.Error("session exists before authorization")
	}
}

func TestLaunchTokenExchange(t *testing.T) {
	manager, _ := newTestSessionManager(t)

	launchToken := manager.launchToken

	sessionToken, err := manager.exchangeLaunchToken(
		launchToken,
	)
	if err != nil {
		t.Fatal("valid launch token was rejected")
	}

	if tokensMatch(launchToken, sessionToken) {
		t.Error("launch and session tokens must be different")
	}

	if manager.launchToken != "" {
		t.Error("launch token was not consumed")
	}

	if !manager.validateSession(sessionToken) {
		t.Error("valid session token was rejected")
	}

	if manager.validateSession(launchToken) {
		t.Error("launch token accepted as session credential")
	}
}

func TestInvalidLaunchToken(t *testing.T) {
	manager, _ := newTestSessionManager(t)

	invalidTokens := []string{
		"",
		"invalid-token",
	}

	for _, token := range invalidTokens {
		if _, err := manager.exchangeLaunchToken(token); err == nil {
			t.Error("invalid launch token was accepted")
		}
	}

	if manager.sessionToken != "" {
		t.Error("invalid token established a session")
	}

	if _, err := manager.exchangeLaunchToken(
		manager.launchToken,
	); err != nil {
		t.Error("invalid attempts consumed the valid launch token")
	}
}

func TestExpiredLaunchToken(t *testing.T) {
	manager, now := newTestSessionManager(t)

	launchToken := manager.launchToken

	*now = now.Add(launchTokenLifetime)

	if _, err := manager.exchangeLaunchToken(
		launchToken,
	); err == nil {
		t.Error("expired launch token was accepted")
	}

	if manager.sessionToken != "" {
		t.Error("expired launch token established a session")
	}
}

func TestLaunchTokenReplay(t *testing.T) {
	manager, _ := newTestSessionManager(t)

	launchToken := manager.launchToken

	sessionToken, err := manager.exchangeLaunchToken(
		launchToken,
	)
	if err != nil {
		t.Fatal("initial token exchange failed")
	}

	if _, err := manager.exchangeLaunchToken(
		launchToken,
	); err == nil {
		t.Error("consumed launch token was accepted again")
	}

	if !manager.validateSession(sessionToken) {
		t.Error("replay attempt invalidated legitimate session")
	}
}

func TestUnauthorizedSession(t *testing.T) {
	manager, _ := newTestSessionManager(t)

	if manager.validateSession("") {
		t.Error("empty credential was accepted")
	}

	if manager.validateSession(manager.launchToken) {
		t.Error("launch token was accepted before exchange")
	}

	sessionToken, err := manager.exchangeLaunchToken(
		manager.launchToken,
	)
	if err != nil {
		t.Fatal("token exchange failed")
	}

	invalidToken, err := generateToken()
	if err != nil {
		t.Fatal("token generation failed")
	}

	if manager.validateSession(invalidToken) {
		t.Error("unauthorized session credential was accepted")
	}

	if !manager.validateSession(sessionToken) {
		t.Error("legitimate session was rejected")
	}
}

func TestSessionIdleExpiration(t *testing.T) {
	manager, now := newTestSessionManager(t)

	sessionToken, err := manager.exchangeLaunchToken(
		manager.launchToken,
	)
	if err != nil {
		t.Fatal("token exchange failed")
	}

	*now = now.Add(sessionIdleTimeout)

	if manager.validateSession(sessionToken) {
		t.Error("inactive session was accepted")
	}
}

func TestSessionActivityRefresh(t *testing.T) {
	manager, now := newTestSessionManager(t)

	sessionToken, err := manager.exchangeLaunchToken(
		manager.launchToken,
	)
	if err != nil {
		t.Fatal("token exchange failed")
	}

	*now = now.Add(30 * time.Minute)

	if !manager.validateSession(sessionToken) {
		t.Fatal("active session was rejected")
	}

	*now = now.Add(45 * time.Minute)

	if !manager.validateSession(sessionToken) {
		t.Error("authorized activity did not refresh session")
	}
}

func TestInvalidCredentialDoesNotRefreshSession(t *testing.T) {
	manager, now := newTestSessionManager(t)

	sessionToken, err := manager.exchangeLaunchToken(
		manager.launchToken,
	)
	if err != nil {
		t.Fatal("token exchange failed")
	}

	*now = now.Add(30 * time.Minute)

	if manager.validateSession("invalid-token") {
		t.Error("invalid session credential accepted")
	}

	*now = now.Add(30 * time.Minute)

	if manager.validateSession(sessionToken) {
		t.Error("invalid credential extended session lifetime")
	}
}

func TestSessionMaximumLifetime(t *testing.T) {
	manager, now := newTestSessionManager(t)

	sessionToken, err := manager.exchangeLaunchToken(
		manager.launchToken,
	)
	if err != nil {
		t.Fatal("token exchange failed")
	}

	for i := 0; i < 47; i++ {
		*now = now.Add(30 * time.Minute)

		if !manager.validateSession(sessionToken) {
			t.Fatal("session expired before maximum lifetime")
		}
	}

	*now = now.Add(30 * time.Minute)

	if manager.validateSession(sessionToken) {
		t.Error("session exceeded maximum lifetime")
	}
}

func TestSessionRevocation(t *testing.T) {
	manager, _ := newTestSessionManager(t)

	launchToken := manager.launchToken

	sessionToken, err := manager.exchangeLaunchToken(
		launchToken,
	)
	if err != nil {
		t.Fatal("token exchange failed")
	}

	manager.revokeSession()

	if manager.validateSession(sessionToken) {
		t.Error("revoked session was accepted")
	}

	if _, err := manager.exchangeLaunchToken(
		launchToken,
	); err == nil {
		t.Error("revoked launch token was accepted")
	}
}

func TestLaunchTokenRevocation(t *testing.T) {
	manager, _ := newTestSessionManager(t)

	launchToken := manager.launchToken

	manager.revokeSession()

	if _, err := manager.exchangeLaunchToken(
		launchToken,
	); err == nil {
		t.Error("revoked unused launch token was accepted")
	}
}

func TestConcurrentLaunchTokenExchange(t *testing.T) {
	manager, _ := newTestSessionManager(t)

	launchToken := manager.launchToken

	const attempts = 100

	var wg sync.WaitGroup
	var successful atomic.Int32

	start := make(chan struct{})

	for i := 0; i < attempts; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			if _, err := manager.exchangeLaunchToken(
				launchToken,
			); err == nil {
				successful.Add(1)
			}
		}()
	}

	close(start)

	wg.Wait()

	if successful.Load() != 1 {
		t.Errorf(
			"successful exchanges = %d; expected exactly 1",
			successful.Load(),
		)
	}
}
