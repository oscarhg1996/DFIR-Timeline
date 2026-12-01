package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

func TestWorkspaceUnavailableIncidentStorage(t *testing.T) {
	profileStore, err := profile.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	app, err := NewApplicationServerWithWorkspace(
		incidentTestHost,
		profileStore,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(app.sessions.shutdown)

	token, err := app.sessions.exchangeLaunchToken(
		app.sessions.launchToken,
	)
	if err != nil {
		t.Fatal(err)
	}

	fixture := incidentAPIFixture{
		app:   app,
		token: token,
	}

	paths := []string{
		"/api/incidents",
		"/api/incidents/00000000-0000-4000-8000-000000000001",
	}

	for _, path := range paths {
		response := fixture.request(
			http.MethodGet,
			path,
			token,
			incidentTestHost,
			"",
		)

		if response.Code != http.StatusServiceUnavailable {
			t.Fatalf(
				"expected 503 for %s, received %d",
				path,
				response.Code,
			)
		}

		var result incidentErrorResponse

		if err := json.Unmarshal(
			response.Body.Bytes(), &result,
		); err != nil {
			t.Fatal(err)
		}

		if result.Code != "storage_unavailable" {
			t.Fatal("incorrect storage error")
		}

		response = fixture.request(
			http.MethodGet,
			path,
			"",
			incidentTestHost,
			"",
		)

		if response.Code != http.StatusUnauthorized {
			t.Fatal("authentication bypass during degraded startup")
		}
	}
}

func TestWorkspaceProfileRemainsAvailable(t *testing.T) {
	profileStore, err := profile.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	app, err := NewApplicationServerWithWorkspace(
		incidentTestHost,
		profileStore,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(app.sessions.shutdown)

	token, err := app.sessions.exchangeLaunchToken(
		app.sessions.launchToken,
	)
	if err != nil {
		t.Fatal(err)
	}

	fixture := incidentAPIFixture{
		app:   app,
		token: token,
	}

	response := fixture.request(
		http.MethodGet,
		"/api/profile",
		token,
		incidentTestHost,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatal("profile functionality unavailable")
	}

	var result profileResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Configured {
		t.Fatal("unexpected configured profile")
	}
}

func TestWorkspaceRequiresProfileStore(t *testing.T) {
	app, err := NewApplicationServerWithWorkspace(
		incidentTestHost,
		nil,
		nil,
	)

	if err == nil || app != nil {
		t.Fatal("workspace accepted missing profile store")
	}
}

func TestWorkspaceLegacyServerExcludesIncidentRoutes(t *testing.T) {
	app, err := NewApplicationServer(incidentTestHost)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(app.sessions.shutdown)

	token, err := app.sessions.exchangeLaunchToken(
		app.sessions.launchToken,
	)
	if err != nil {
		t.Fatal(err)
	}

	fixture := incidentAPIFixture{
		app:   app,
		token: token,
	}

	response := fixture.request(
		http.MethodGet,
		"/api/incidents",
		token,
		incidentTestHost,
		"",
	)

	if response.Code != http.StatusNotFound {
		t.Fatalf(
			"unexpected legacy incident response: %d",
			response.Code,
		)
	}
}

func TestWorkspaceRevokedSession(t *testing.T) {
	fixture := newIncidentAPIFixture(t)

	fixture.app.sessions.revokeSession()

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
			t.Fatal("revoked session retained incident access")
		}
	}
}
