package server

import (
	"net/http"
	"testing"
	"time"
)

func TestIncidentSessionPassiveRequests(t *testing.T) {
	fixture := newIncidentAPIFixture(t)
	manager := fixture.app.sessions

	manager.mu.Lock()

	original := manager.sessionLastUsed

	manager.now = func() time.Time {
		return original.Add(30 * time.Minute)
	}

	manager.mu.Unlock()

	for _, path := range []string{
		"/api/incidents",
		"/api/incidents/" + fixture.record.ID,
	} {
		response := fixture.request(
			http.MethodGet,
			path,
			fixture.token,
			incidentTestHost,
			"",
		)

		if response.Code != http.StatusOK {
			t.Fatalf("unexpected status: %d", response.Code)
		}
	}

	manager.mu.Lock()
	lastUsed := manager.sessionLastUsed
	manager.mu.Unlock()

	if !lastUsed.Equal(original) {
		t.Fatal("passive incident requests extended session lifetime")
	}
}

func TestIncidentSessionIdleExpiration(t *testing.T) {
	fixture := newIncidentAPIFixture(t)
	manager := fixture.app.sessions

	manager.mu.Lock()

	expiration := manager.sessionLastUsed.Add(
		60 * time.Minute,
	)

	manager.now = func() time.Time {
		return expiration
	}

	manager.mu.Unlock()

	for _, path := range []string{
		"/api/incidents",
		"/api/incidents/" + fixture.record.ID,
	} {
		response := fixture.request(
			http.MethodGet,
			path,
			fixture.token,
			incidentTestHost,
			"",
		)

		if response.Code != http.StatusUnauthorized {
			t.Fatal("expired session retained incident access")
		}
	}
}

func TestIncidentSessionAbsoluteExpiration(t *testing.T) {
	fixture := newIncidentAPIFixture(t)
	manager := fixture.app.sessions

	manager.mu.Lock()

	expiration := manager.sessionCreatedAt.Add(
		24 * time.Hour,
	)

	manager.sessionLastUsed = expiration.Add(
		-1 * time.Minute,
	)

	manager.now = func() time.Time {
		return expiration
	}

	manager.mu.Unlock()

	response := fixture.request(
		http.MethodGet,
		"/api/incidents",
		fixture.token,
		incidentTestHost,
		"",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatal("absolute session expiration was bypassed")
	}
}
