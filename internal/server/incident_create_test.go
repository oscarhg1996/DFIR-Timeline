package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

type incidentCreationFixture struct {
	incidentAPIFixture
	profileStore *profile.Store
}

func newIncidentCreationFixture(
	t *testing.T,
	configured bool,
) incidentCreationFixture {
	t.Helper()

	fixture := newIncidentAPIFixture(t)

	profileStore, err := profile.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if configured {
		_, err = profileStore.Create(
			"Jane",
			"Doe",
			"123456",
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	app, err := NewApplicationServerWithWorkspace(
		incidentTestHost,
		profileStore,
		fixture.store,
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

	fixture.app = app
	fixture.token = token

	return incidentCreationFixture{
		incidentAPIFixture: fixture,
		profileStore:       profileStore,
	}
}

func (f incidentCreationFixture) createRequest(
	body string,
	token string,
	origin string,
	contentType string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		http.MethodPost,
		"http://"+incidentTestHost+"/api/incidents",
		strings.NewReader(body),
	)

	if token != "" {
		request.Header.Set(
			"Authorization", "Bearer "+token,
		)
	}

	if origin != "" {
		request.Header.Set("Origin", origin)
	}

	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	response := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		response,
		request,
	)

	return response
}

func (f incidentCreationFixture) validRequest(
	body string,
) *httptest.ResponseRecorder {
	return f.createRequest(
		body,
		f.token,
		"http://"+incidentTestHost,
		"application/json",
	)
}

func (f incidentCreationFixture) requireCount(
	t *testing.T,
	expected int,
) {
	t.Helper()

	catalog, err := f.store.Catalog()
	if err != nil {
		t.Fatal(err)
	}

	if len(catalog) != expected {
		t.Fatalf(
			"expected %d investigations, found %d",
			expected,
			len(catalog),
		)
	}
}

func TestIncidentCreateSuccess(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	response := f.validRequest(`{
        "title":"New Synthetic Investigation",
        "case_number":"API-002",
        "description":"Synthetic findings",
        "severity":"high",
        "display_timezone":"America/New_York"
    }`)

	if response.Code != http.StatusCreated {
		t.Fatalf(
			"unexpected response: %d %s",
			response.Code,
			response.Body.String(),
		)
	}

	var result incident.VersionedIncident

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	record := result.Record

	if record.ID == "" ||
		record.ID == f.record.ID ||
		record.Revision != 1 ||
		record.Metadata.Title != "New Synthetic Investigation" ||
		record.Metadata.CaseNumber != "API-002" ||
		record.Metadata.Description != "Synthetic findings" ||
		record.Metadata.Severity != "high" ||
		record.Settings.DisplayTimezone != "America/New_York" {
		t.Fatal("incorrect incident metadata")
	}

	if record.Metadata.Investigator.FirstName != "Jane" ||
		record.Metadata.Investigator.LastName != "Doe" {
		t.Fatal("incorrect investigator assignment")
	}

	if record.CreatedAt.IsZero() ||
		!record.CreatedAt.Equal(record.UpdatedAt) {
		t.Fatal("incorrect incident timestamps")
	}

	_, offset := record.CreatedAt.Zone()

	if offset != 0 {
		t.Fatal("creation timestamp is not UTC")
	}

	if response.Header().Get("Location") !=
		"/api/incidents/"+record.ID {
		t.Fatal("incorrect incident location")
	}

	persisted, err := f.store.LoadByID(record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if persisted.VersionToken != result.VersionToken {
		t.Fatal("persisted version token differs")
	}

	f.requireCount(t, 2)
}

func TestIncidentCreateDefaults(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	response := f.validRequest(
		`{"title":"Minimal Investigation"}`,
	)

	if response.Code != http.StatusCreated {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	var result incident.VersionedIncident

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Record.Metadata.Severity != "unassigned" ||
		result.Record.Metadata.Status != "open" ||
		result.Record.Metadata.Disposition != "undetermined" ||
		result.Record.Settings.DisplayTimezone != "UTC" {
		t.Fatal("incorrect default values")
	}

	f.requireCount(t, 2)
}

func TestIncidentCreateRequiresAuthentication(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	for _, token := range []string{
		"",
		strings.Repeat("A", 43),
	} {
		response := f.createRequest(
			`{"title":"Unauthorized Investigation"}`,
			token,
			"http://"+incidentTestHost,
			"application/json",
		)

		if response.Code != http.StatusUnauthorized {
			t.Fatalf("unexpected status: %d", response.Code)
		}
	}

	f.requireCount(t, 1)
}

func TestIncidentCreateRequiresOrigin(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	for _, origin := range []string{
		"",
		"https://example.invalid",
		"null",
	} {
		response := f.createRequest(
			`{"title":"Invalid Origin Investigation"}`,
			f.token,
			origin,
			"application/json",
		)

		if response.Code != http.StatusForbidden {
			t.Fatalf("unexpected status: %d", response.Code)
		}
	}

	f.requireCount(t, 1)
}

func TestIncidentCreateRequiresProfile(t *testing.T) {
	f := newIncidentCreationFixture(t, false)

	response := f.validRequest(
		`{"title":"Unconfigured Investigator"}`,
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

	if result.Code != "profile_required" {
		t.Fatal("incorrect profile requirement response")
	}

	f.requireCount(t, 1)
}

func TestIncidentCreateDuplicateTitle(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	body, err := json.Marshal(
		incidentCreateRequest{
			Title: f.record.Metadata.Title,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	response := f.validRequest(string(body))

	if response.Code != http.StatusConflict {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	var result incidentDuplicateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Code != "duplicate_incident" ||
		len(result.Matches) != 1 ||
		!result.Matches[0].TitleMatches ||
		result.SuggestedTitle == "" {
		t.Fatal("incorrect duplicate warning")
	}

	f.requireCount(t, 1)
}

func TestIncidentCreateDuplicateCaseNumber(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	body, err := json.Marshal(
		incidentCreateRequest{
			Title:      "Different Investigation",
			CaseNumber: f.record.Metadata.CaseNumber,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	response := f.validRequest(string(body))

	if response.Code != http.StatusConflict {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	var result incidentDuplicateResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if len(result.Matches) != 1 ||
		!result.Matches[0].CaseNumberMatches ||
		result.Matches[0].TitleMatches {
		t.Fatal("incorrect case number conflict")
	}

	f.requireCount(t, 1)
}

func TestIncidentCreateRejectsControlledFields(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	requests := []string{
		`{"title":"Test","incident_id":"custom-id"}`,
		`{"title":"Test","investigator":"Someone Else"}`,
		`{"title":"Test","revision":99}`,
		`{"title":"Test","created_at":"2020-01-01T00:00:00Z"}`,
		`{"title":"Test","storage_path":"C:\\Windows"}`,
		`{"title":"Test","schema_version":99}`,
		`{"title":"Test","allow_duplicate":true}`,
		`{"title":"Test","status":"closed"}`,
	}

	for _, body := range requests {
		response := f.validRequest(body)

		if response.Code != http.StatusBadRequest {
			t.Fatalf(
				"controlled field accepted: %s",
				body,
			)
		}
	}

	f.requireCount(t, 1)
}

func TestIncidentCreateRejectsMalformedJSON(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	requests := []string{
		``,
		`{`,
		`null`,
		`[]`,
		`"text"`,
		`{"title":"First","title":"Second"}`,
		`{"title":"First","TITLE":"Second"}`,
		`{"title":"First"} {"title":"Second"}`,
		`{"title":null}`,
		`{"title":42}`,
		`{"title":"Test","description":null}`,
	}

	for _, body := range requests {
		response := f.validRequest(body)

		if response.Code != http.StatusBadRequest {
			t.Fatalf(
				"malformed request accepted: %q",
				body,
			)
		}
	}

	f.requireCount(t, 1)
}

func TestIncidentCreateRejectsInvalidMetadata(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	requests := []string{
		`{}`,
		`{"title":""}`,
		`{"title":"   "}`,
		`{"title":"Test","severity":"unknown"}`,
		`{"title":"Test","display_timezone":"Invalid/Timezone"}`,
		`{"title":"` + strings.Repeat("A", 251) + `"}`,
		`{"title":"Test","case_number":"` +
			strings.Repeat("B", 101) + `"}`,
		`{"title":"Test","description":"` +
			strings.Repeat("C", 20001) + `"}`,
	}

	for _, body := range requests {
		response := f.validRequest(body)

		if response.Code != http.StatusBadRequest {
			t.Fatal("invalid metadata was accepted")
		}
	}

	f.requireCount(t, 1)
}

func TestIncidentCreateRejectsUnsupportedContentType(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	for _, contentType := range []string{
		"",
		"text/plain",
		"application/xml",
		"application/x-www-form-urlencoded",
	} {
		response := f.createRequest(
			`{"title":"Test"}`,
			f.token,
			"http://"+incidentTestHost,
			contentType,
		)

		if response.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("unexpected status: %d", response.Code)
		}
	}

	f.requireCount(t, 1)
}

func TestIncidentCreateRejectsOversizedRequest(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	body := `{"title":"Test","description":"` +
		strings.Repeat("A", maxIncidentRequestSize) +
		`"}`

	response := f.validRequest(body)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	f.requireCount(t, 1)
}

func TestIncidentCreateStorageUnavailable(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}

	response := f.validRequest(
		`{"title":"Unavailable Storage Investigation"}`,
	)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("unexpected status: %d", response.Code)
	}
}

func TestIncidentCreateRevokedSession(t *testing.T) {
	f := newIncidentCreationFixture(t, true)

	f.app.sessions.revokeSession()

	response := f.validRequest(
		`{"title":"Revoked Session Investigation"}`,
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	f.requireCount(t, 1)
}
