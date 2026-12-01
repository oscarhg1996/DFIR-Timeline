package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

const incidentTestHost = "127.0.0.1:49152"

type incidentAPIFixture struct {
	app       *ApplicationServer
	store     *incident.Store
	record    incident.Incident
	token     string
	directory string
	name      string
}

func newIncidentAPIFixture(t *testing.T) incidentAPIFixture {
	t.Helper()

	directory := t.TempDir()

	store, err := incident.OpenStore(directory)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = store.Close()
	})

	profileStore, err := profile.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	investigator, err := profile.NewInvestigator(
		"John", "Doe",
	)
	if err != nil {
		t.Fatal(err)
	}

	record, err := incident.New(
		incident.CreateInput{
			Title:           "Synthetic API Investigation",
			CaseNumber:      "API-001",
			DisplayTimezone: "UTC",
		},
		investigator,
	)
	if err != nil {
		t.Fatal(err)
	}

	name, err := store.Create(record)
	if err != nil {
		t.Fatal(err)
	}

	app, err := NewApplicationServerWithWorkspace(
		incidentTestHost,
		profileStore,
		store,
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

	return incidentAPIFixture{
		app:       app,
		store:     store,
		record:    record,
		token:     token,
		directory: directory,
		name:      name,
	}
}

func (f incidentAPIFixture) request(
	method string,
	path string,
	token string,
	host string,
	origin string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method,
		"http://"+incidentTestHost+path,
		nil,
	)

	request.Host = host

	if token != "" {
		request.Header.Set(
			"Authorization", "Bearer "+token,
		)
	}

	if origin != "" {
		request.Header.Set("Origin", origin)
	}

	response := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		response, request,
	)

	return response
}

func TestIncidentAPIList(t *testing.T) {
	f := newIncidentAPIFixture(t)

	response := f.request(
		http.MethodGet,
		"/api/incidents",
		f.token,
		incidentTestHost,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	var result incidentCatalogResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if len(result.Incidents) != 1 ||
		result.Incidents[0].ID != f.record.ID ||
		result.Incidents[0].State != incident.CatalogAvailable {
		t.Fatal("incorrect incident catalog")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Error("missing cache protection")
	}

	if strings.Contains(response.Body.String(), f.name) ||
		strings.Contains(response.Body.String(), f.directory) {
		t.Error("physical storage path exposed")
	}
}

func TestIncidentAPIOpen(t *testing.T) {
	f := newIncidentAPIFixture(t)

	response := f.request(
		http.MethodGet,
		"/api/incidents/"+f.record.ID,
		f.token,
		incidentTestHost,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	var result incident.VersionedIncident

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	expected, err := incident.RecordVersion(f.record)
	if err != nil {
		t.Fatal(err)
	}

	if result.Record.ID != f.record.ID ||
		result.VersionToken != expected {
		t.Fatal("incorrect incident response")
	}
}

func TestIncidentAPIRequiresAuthentication(t *testing.T) {
	f := newIncidentAPIFixture(t)

	paths := []string{
		"/api/incidents",
		"/api/incidents/" + f.record.ID,
	}

	for _, path := range paths {
		for _, token := range []string{
			"",
			strings.Repeat("A", 43),
		} {
			response := f.request(
				http.MethodGet,
				path,
				token,
				incidentTestHost,
				"",
			)

			if response.Code != http.StatusUnauthorized {
				t.Fatalf("unexpected status: %d", response.Code)
			}

			if strings.Contains(
				response.Body.String(),
				f.record.Metadata.Title,
			) {
				t.Error("unauthenticated incident disclosure")
			}
		}
	}
}

func TestIncidentAPIRejectsForeignHost(t *testing.T) {
	f := newIncidentAPIFixture(t)

	response := f.request(
		http.MethodGet,
		"/api/incidents",
		f.token,
		"example.invalid",
		"",
	)

	if response.Code < 400 ||
		response.Code >= 500 {
		t.Fatalf("foreign host accepted: %d", response.Code)
	}
}

func TestIncidentAPIRejectsForeignOrigin(t *testing.T) {
	f := newIncidentAPIFixture(t)

	response := f.request(
		http.MethodGet,
		"/api/incidents",
		f.token,
		incidentTestHost,
		"https://example.invalid",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf("unexpected status: %d", response.Code)
	}
}

func TestIncidentAPIRejectsInvalidID(t *testing.T) {
	f := newIncidentAPIFixture(t)

	response := f.request(
		http.MethodGet,
		"/api/incidents/not-a-uuid",
		f.token,
		incidentTestHost,
		"",
	)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status: %d", response.Code)
	}
}

func TestIncidentAPIUnknownID(t *testing.T) {
	f := newIncidentAPIFixture(t)

	response := f.request(
		http.MethodGet,
		"/api/incidents/00000000-0000-4000-8000-000000000001",
		f.token,
		incidentTestHost,
		"",
	)

	if response.Code != http.StatusNotFound {
		t.Fatalf("unexpected status: %d", response.Code)
	}
}

func TestIncidentAPIRecoveryRequired(t *testing.T) {
	f := newIncidentAPIFixture(t)

	path := filepath.Join(
		f.directory,
		f.name,
		"incident.json",
	)

	if err := os.WriteFile(
		path, []byte("{invalid"), 0600,
	); err != nil {
		t.Fatal(err)
	}

	response := f.request(
		http.MethodGet,
		"/api/incidents/"+f.record.ID,
		f.token,
		incidentTestHost,
		"",
	)

	if response.Code != http.StatusConflict {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	var result incidentErrorResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Code != "recovery_required" {
		t.Error("incorrect recovery classification")
	}
}

func TestIncidentAPIIdentityConflict(t *testing.T) {
	f := newIncidentAPIFixture(t)

	duplicatePath := filepath.Join(
		f.directory,
		"Duplicate-"+f.record.ID,
	)

	if err := os.Mkdir(duplicatePath, 0700); err != nil {
		t.Fatal(err)
	}

	response := f.request(
		http.MethodGet,
		"/api/incidents/"+f.record.ID,
		f.token,
		incidentTestHost,
		"",
	)

	if response.Code != http.StatusConflict {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	var result incidentErrorResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Code != "identity_conflict" {
		t.Error("incorrect identity classification")
	}
}

func TestIncidentAPIStorageUnavailable(t *testing.T) {
	f := newIncidentAPIFixture(t)

	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"/api/incidents",
		"/api/incidents/" + f.record.ID,
	} {
		response := f.request(
			http.MethodGet,
			path,
			f.token,
			incidentTestHost,
			"",
		)

		if response.Code != http.StatusServiceUnavailable {
			t.Fatalf("unexpected status: %d", response.Code)
		}
	}
}

func TestIncidentAPIRejectsUnsupportedMutations(t *testing.T) {
	f := newIncidentAPIFixture(t)

	for _, method := range []string{
		http.MethodPost,
		http.MethodPatch,
		http.MethodDelete,
	} {
		response := f.request(
			method,
			"/api/incidents/"+f.record.ID,
			f.token,
			incidentTestHost,
			"http://"+incidentTestHost,
		)

		if response.Code != http.StatusMethodNotAllowed &&
			response.Code != http.StatusNotFound {
			t.Fatalf(
				"unexpected mutation response: %s %d",
				method,
				response.Code,
			)
		}
	}

	current, err := f.store.LoadByID(f.record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if current.Record.Revision != f.record.Revision {
		t.Error("read-only API changed the incident")
	}
}
