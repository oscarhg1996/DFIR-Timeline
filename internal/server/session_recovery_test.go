package server

import (
	"errors"
	"testing"
	"time"
)

func newRecoveryTestManager(
	t *testing.T,
) (*sessionManager, string, *time.Time) {
	t.Helper()

	manager, err := newSessionManager()

	if err != nil {
		t.Fatal(err)
	}

	now := manager.now()

	manager.now = func() time.Time {
		return now
	}

	token, err := manager.exchangeLaunchToken(
		manager.launchToken,
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(manager.shutdown)

	return manager, token, &now
}

func successfulPINVerification() (bool, error) {
	return true, nil
}

func TestRecoveryAfterIdleExpiration(t *testing.T) {
	manager, original, now :=
		newRecoveryTestManager(t)

	*now = now.Add(sessionIdleTimeout)

	recovered, err := manager.recoverSession(
		successfulPINVerification,
	)

	if err != nil {
		t.Fatal(err)
	}

	if recovered == original {
		t.Fatal("previous credential reused")
	}

	if manager.verifySession(original) {
		t.Error("previous credential remains valid")
	}

	if !manager.verifySession(recovered) {
		t.Error("recovered credential rejected")
	}
}

func TestRecoveryAfterAbsoluteExpiration(t *testing.T) {
	manager, original, now :=
		newRecoveryTestManager(t)

	*now = now.Add(
		sessionMaxLifetime - time.Minute,
	)

	manager.sessionLastUsed = *now

	*now = now.Add(time.Minute)

	recovered, err := manager.recoverSession(
		successfulPINVerification,
	)

	if err != nil {
		t.Fatal(err)
	}

	if recovered == original ||
		!manager.verifySession(recovered) ||
		manager.verifySession(original) {
		t.Error("absolute expiration recovery failed")
	}
}

func TestRecoveryRejectsIncorrectPIN(t *testing.T) {
	manager, original, now :=
		newRecoveryTestManager(t)

	*now = now.Add(sessionIdleTimeout)

	token, err := manager.recoverSession(
		func() (bool, error) {
			return false, nil
		},
	)

	if token != "" ||
		!errors.Is(err, errIncorrectRecoveryPIN) {
		t.Fatal("incorrect PIN was not rejected")
	}

	if manager.verifySession(original) {
		t.Error("expired credential was restored")
	}

	// A correct PIN must work immediately.
	token, err = manager.recoverSession(
		successfulPINVerification,
	)

	if err != nil || token == "" {
		t.Error("incorrect attempt prevented immediate retry")
	}
}

func TestRecoveryRejectsActiveSession(t *testing.T) {
	manager, original, _ :=
		newRecoveryTestManager(t)

	verificationCalled := false

	token, err := manager.recoverSession(
		func() (bool, error) {
			verificationCalled = true
			return true, nil
		},
	)

	if token != "" ||
		!errors.Is(err, errRecoveryUnavailable) {
		t.Error("active session was replaced")
	}

	if verificationCalled {
		t.Error("unnecessary PIN verification performed")
	}

	if !manager.verifySession(original) {
		t.Error("active session was invalidated")
	}
}

func TestRecoveryRejectsActiveLaunchCredential(t *testing.T) {
	manager, err := newSessionManager()

	if err != nil {
		t.Fatal(err)
	}

	defer manager.shutdown()

	token, err := manager.recoverSession(
		successfulPINVerification,
	)

	if token != "" ||
		!errors.Is(err, errRecoveryUnavailable) {
		t.Error("recovery bypassed active launch credential")
	}
}

func TestRecoveryRejectsShutdown(t *testing.T) {
	manager, original, _ :=
		newRecoveryTestManager(t)

	manager.shutdown()

	token, err := manager.recoverSession(
		successfulPINVerification,
	)

	if token != "" ||
		!errors.Is(err, errRecoveryUnavailable) {
		t.Error("recovery succeeded after shutdown")
	}

	if manager.verifySession(original) {
		t.Error("original credential survived shutdown")
	}
}

func TestRecoveryInterruptedByShutdown(t *testing.T) {
	manager, _, now :=
		newRecoveryTestManager(t)

	*now = now.Add(sessionIdleTimeout)

	token, err := manager.recoverSession(
		func() (bool, error) {
			manager.shutdown()
			return true, nil
		},
	)

	if token != "" ||
		!errors.Is(err, errRecoveryUnavailable) {
		t.Error("credential issued during shutdown")
	}
}

func TestRecoveryRejectsOverlappingVerification(t *testing.T) {
	manager, _, now :=
		newRecoveryTestManager(t)

	*now = now.Add(sessionIdleTimeout)

	token, err := manager.recoverSession(
		func() (bool, error) {
			overlapping, overlapErr :=
				manager.recoverSession(
					successfulPINVerification,
				)

			if overlapping != "" ||
				!errors.Is(overlapErr, errRecoveryBusy) {
				t.Error("overlapping verification accepted")
			}

			return true, nil
		},
	)

	if err != nil ||
		!manager.verifySession(token) {
		t.Error("original recovery failed")
	}
}

func TestRecoveryResetsSessionLifetime(t *testing.T) {
	manager, _, now :=
		newRecoveryTestManager(t)

	*now = now.Add(sessionIdleTimeout)

	token, err := manager.recoverSession(
		successfulPINVerification,
	)

	if err != nil {
		t.Fatal(err)
	}

	*now = now.Add(
		sessionIdleTimeout - time.Second,
	)

	if !manager.verifySession(token) {
		t.Fatal("recovered session expired prematurely")
	}

	*now = now.Add(time.Second)

	if manager.verifySession(token) {
		t.Error("recovered session exceeded idle timeout")
	}
}

func TestRecoveryRevokesMatchingCredential(t *testing.T) {
	manager, _, now :=
		newRecoveryTestManager(t)

	*now = now.Add(sessionIdleTimeout)

	token, err := manager.recoverSession(
		successfulPINVerification,
	)

	if err != nil {
		t.Fatal(err)
	}

	manager.revokeMatchingSession(token)

	if manager.verifySession(token) {
		t.Error("revoked credential remains valid")
	}

	recovered, err := manager.recoverSession(
		successfulPINVerification,
	)

	if err != nil ||
		recovered == token ||
		!manager.verifySession(recovered) {
		t.Error("session could not recover after revocation")
	}
}

func TestRecoveryRevocationPreservesNewerCredential(t *testing.T) {
	manager, original, now :=
		newRecoveryTestManager(t)

	*now = now.Add(sessionIdleTimeout)

	token, err := manager.recoverSession(
		successfulPINVerification,
	)

	if err != nil {
		t.Fatal(err)
	}

	manager.revokeMatchingSession(original)

	if !manager.verifySession(token) {
		t.Error("stale revocation invalidated newer session")
	}
}

func TestRecoveryPropagatesVerificationFailure(t *testing.T) {
	manager, _, now :=
		newRecoveryTestManager(t)

	*now = now.Add(sessionIdleTimeout)

	expected := errors.New(
		"synthetic profile storage failure",
	)

	token, err := manager.recoverSession(
		func() (bool, error) {
			return false, expected
		},
	)

	if token != "" || !errors.Is(err, expected) {
		t.Error("verification failure was not propagated")
	}

	token, err = manager.recoverSession(
		successfulPINVerification,
	)

	if err != nil || !manager.verifySession(token) {
		t.Error("verification failure prevented recovery")
	}
}
