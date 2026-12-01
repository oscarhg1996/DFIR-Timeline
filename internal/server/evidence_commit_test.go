package server

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

func TestEvidenceCommitAuthorization(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString(
		make([]byte, 32),
	)

	cases := []struct {
		name         string
		change       func(*sessionManager)
		invalidToken bool
		cancelled    bool
		want         error
	}{
		{
			name: "valid session",
		},
		{
			name: "revoked session",
			change: func(s *sessionManager) {
				s.revokeSession()
			},
			want: incident.ErrEvidenceAccessExpired,
		},
		{
			name: "idle expired",
			change: func(s *sessionManager) {
				s.sessionLastUsed =
					s.sessionLastUsed.Add(-sessionIdleTimeout)
			},
			want: incident.ErrEvidenceAccessExpired,
		},
		{
			name: "maximum lifetime expired",
			change: func(s *sessionManager) {
				s.sessionCreatedAt =
					s.sessionCreatedAt.Add(-sessionMaxLifetime)
			},
			want: incident.ErrEvidenceAccessExpired,
		},
		{
			name: "shutdown",
			change: func(s *sessionManager) {
				s.shutdown()
			},
			want: incident.ErrEvidenceAccessExpired,
		},
		{
			name:         "invalid credential",
			invalidToken: true,
			want:         incident.ErrEvidenceAccessExpired,
		},
		{
			name:      "cancelled request",
			cancelled: true,
			want:      context.Canceled,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()

			manager := &sessionManager{
				now: func() time.Time {
					return now
				},
				sessionToken:     token,
				sessionCreatedAt: now,
				sessionLastUsed:  now,
			}

			if tc.change != nil {
				tc.change(manager)
			}

			supplied := token

			if tc.invalidToken {
				supplied = "invalid-token"
			}

			ctx, cancel := context.WithCancel(
				context.Background(),
			)

			defer cancel()

			if tc.cancelled {
				cancel()
			}

			calls := 0

			err := manager.commitEvidence(
				ctx,
				supplied,
				func() error {
					calls++
					return nil
				},
			)

			if !errors.Is(err, tc.want) {
				t.Fatalf(
					"expected %v, got %v",
					tc.want, err,
				)
			}

			expectedCalls := 1

			if tc.want != nil {
				expectedCalls = 0
			}

			if calls != expectedCalls {
				t.Fatalf(
					"expected %d commit calls, got %d",
					expectedCalls, calls,
				)
			}
		})
	}
}

func TestEvidenceCommitReturnsPersistenceError(t *testing.T) {
	now := time.Now()

	token := base64.RawURLEncoding.EncodeToString(
		make([]byte, 32),
	)

	manager := &sessionManager{
		now: func() time.Time {
			return now
		},
		sessionToken:     token,
		sessionCreatedAt: now,
		sessionLastUsed:  now,
	}

	failure := errors.New("synthetic persistence failure")

	err := manager.commitEvidence(
		context.Background(),
		token,
		func() error {
			return failure
		},
	)

	if !errors.Is(err, failure) {
		t.Fatal("persistence error was not propagated")
	}
}
