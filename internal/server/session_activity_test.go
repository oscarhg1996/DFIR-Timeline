package server

import (
	"strings"
	"testing"
	"time"
)

func newActivityTestSession(
	t *testing.T,
) (*sessionManager, string, *time.Time) {
	t.Helper()

	manager, err := newSessionManager()
	if err != nil {
		t.Fatal("session manager initialization failed")
	}

	now := time.Now()

	manager.now = func() time.Time {
		return now
	}

	token, err := manager.exchangeLaunchToken(
		manager.launchToken,
	)

	if err != nil {
		t.Fatal("session initialization failed")
	}

	t.Cleanup(manager.revokeSession)

	return manager, token, &now
}

func TestPassiveVerificationDoesNotExtendSession(t *testing.T) {
	manager, token, now := newActivityTestSession(t)

	originalActivity := manager.sessionLastUsed

	for minute := 1; minute < 60; minute++ {
		*now = originalActivity.Add(
			time.Duration(minute) * time.Minute,
		)

		if !manager.verifySession(token) {
			t.Fatal("valid session rejected before inactivity deadline")
		}

		if !manager.sessionLastUsed.Equal(originalActivity) {
			t.Fatal("passive verification extended inactivity deadline")
		}
	}

	*now = originalActivity.Add(sessionIdleTimeout)

	if manager.verifySession(token) {
		t.Error("inactive session accepted at expiration deadline")
	}

	if manager.sessionToken != "" {
		t.Error("expired session credential was not cleared")
	}
}

func TestAuthorizedActivityExtendsIdleDeadline(t *testing.T) {
	manager, token, now := newActivityTestSession(t)

	originalActivity := manager.sessionLastUsed

	*now = originalActivity.Add(59 * time.Minute)

	if !manager.validateSession(token) {
		t.Fatal("authorized activity was rejected")
	}

	if !manager.sessionLastUsed.Equal(*now) {
		t.Fatal("authorized activity did not update timestamp")
	}

	*now = originalActivity.Add(60 * time.Minute)

	if !manager.verifySession(token) {
		t.Error("active session expired at original idle deadline")
	}

	*now = originalActivity.Add(119 * time.Minute)

	if manager.verifySession(token) {
		t.Error("session accepted at updated idle deadline")
	}
}

func TestInvalidCredentialDoesNotExtendActivity(t *testing.T) {
	manager, token, now := newActivityTestSession(t)

	originalActivity := manager.sessionLastUsed

	invalidToken := strings.Repeat("A", 43)

	if invalidToken == token {
		invalidToken = strings.Repeat("B", 42) + "A"
	}

	*now = originalActivity.Add(30 * time.Minute)

	if manager.validateSession(invalidToken) {
		t.Error("invalid credential accepted")
	}

	if manager.verifySession(invalidToken) {
		t.Error("invalid credential accepted by passive verification")
	}

	if !manager.sessionLastUsed.Equal(originalActivity) {
		t.Error("invalid credential extended inactivity deadline")
	}
}

func TestActivityCannotExtendAbsoluteLifetime(t *testing.T) {
	manager, token, now := newActivityTestSession(t)

	created := manager.sessionCreatedAt

	for minute := 30; minute < 1440; minute += 30 {
		*now = created.Add(
			time.Duration(minute) * time.Minute,
		)

		if !manager.validateSession(token) {
			t.Fatal("active session expired prematurely")
		}
	}

	*now = created.Add(sessionMaxLifetime)

	if manager.validateSession(token) {
		t.Error("activity bypassed absolute session expiration")
	}

	if manager.verifySession(token) {
		t.Error("expired session remained available")
	}
}

func TestPassiveVerificationRejectsRevokedSession(t *testing.T) {
	manager, token, _ := newActivityTestSession(t)

	if !manager.verifySession(token) {
		t.Fatal("initial session verification failed")
	}

	manager.revokeSession()

	if manager.verifySession(token) {
		t.Error("revoked session remained authorized")
	}
}
