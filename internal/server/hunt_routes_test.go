package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

const huntTestHost = "127.0.0.1:28433"

type huntAPIFixture struct {
	handler http.Handler
	token   string
	store   *hunt.Store
	manager *sessionManager
}

func newHuntAPIFixture(
	t *testing.T,
	configured bool,
	available bool,
) huntAPIFixture {
	t.Helper()

	manager, err := newSessionManager()

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(manager.shutdown)

	token, err := manager.exchangeLaunchToken(
		manager.launchToken,
	)

	if err != nil {
		t.Fatal(err)
	}

	profileStore, err := profile.NewStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	if configured {
		if _, err := profileStore.Create(
			"Jane", "Doe", "123456",
		); err != nil {
			t.Fatal(err)
		}
	}

	var store *hunt.Store

	if available {
		store, err = hunt.OpenStore(t.TempDir())

		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() {
			if err := store.Close(); err != nil {
				t.Error(err)
			}
		})
	}

	mux := http.NewServeMux()

	registerHuntRoutes(
		mux,
		manager,
		store,
		profileStore,
		"http://"+huntTestHost,
	)

	return huntAPIFixture{
		handler: newHTTPServer(
			huntTestHost, mux,
		).Handler,
		token:   token,
		store:   store,
		manager: manager,
	}
}

func (f huntAPIFixture) request(
	method string,
	path string,
	body string,
	token string,
	origin string,
	contentType string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method,
		"http://"+huntTestHost+path,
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

	f.handler.ServeHTTP(response, request)

	return response
}

func (f huntAPIFixture) valid(
	method string,
	path string,
	body string,
) *httptest.ResponseRecorder {
	return f.request(
		method,
		path,
		body,
		f.token,
		"http://"+huntTestHost,
		"application/json",
	)
}

func TestHuntAPICreateAndGet(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	response := f.valid(
		http.MethodPost,
		"/api/hunts",
		`{"title":"Synthetic threat hunt","case_number":"H-001"}`,
	)

	if response.Code != http.StatusCreated {
		t.Fatalf("unexpected status: %d %s",
			response.Code, response.Body.String())
	}

	var record hunt.Hunt

	if err := json.Unmarshal(
		response.Body.Bytes(), &record,
	); err != nil {
		t.Fatal(err)
	}

	if record.ID == "" ||
		record.Revision != 1 ||
		record.Metadata.Investigator != "Jane Doe" ||
		record.Metadata.Status != hunt.StatusOpen {
		t.Fatal("unexpected hunt metadata")
	}

	if response.Header().Get("Location") !=
		"/api/hunts/"+record.ID {
		t.Fatal("invalid hunt location")
	}

	response = f.valid(
		http.MethodGet,
		"/api/hunts/"+record.ID,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatal("unable to retrieve created hunt")
	}

	saved, err := f.store.Get(record.ID)

	if err != nil || saved.ID != record.ID {
		t.Fatal("hunt was not persisted")
	}
}

func TestHuntAPIList(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	response := f.valid(
		http.MethodGet, "/api/hunts", "",
	)

	if response.Code != http.StatusOK ||
		strings.TrimSpace(response.Body.String()) != "[]" {
		t.Fatal("expected empty hunt catalog")
	}

	response = f.valid(
		http.MethodPost,
		"/api/hunts",
		`{"title":"Catalog test"}`,
	)

	if response.Code != http.StatusCreated {
		t.Fatal("unable to create hunt")
	}

	response = f.valid(
		http.MethodGet, "/api/hunts", "",
	)

	var catalog []huntCatalogEntry

	if err := json.Unmarshal(
		response.Body.Bytes(), &catalog,
	); err != nil {
		t.Fatal(err)
	}

	if response.Code != http.StatusOK ||
		len(catalog) != 1 ||
		catalog[0].Title != "Catalog test" {
		t.Fatal("incorrect hunt catalog")
	}
}

func TestHuntAPIRequiresAuthentication(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	for _, path := range []string{
		"/api/hunts",
		"/api/hunts/categories",
		"/api/hunts/invalid-id",
	} {
		response := f.request(
			http.MethodGet,
			path, "", "", "", "",
		)

		if response.Code != http.StatusUnauthorized {
			t.Fatal("unauthenticated hunt request accepted")
		}
	}

	response := f.request(
		http.MethodPost,
		"/api/hunts",
		`{"title":"Unauthorized"}`,
		"",
		"http://"+huntTestHost,
		"application/json",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatal("unauthenticated hunt creation accepted")
	}
}

func TestHuntAPIRequiresOrigin(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	for _, origin := range []string{
		"",
		"null",
		"https://example.invalid",
	} {
		response := f.request(
			http.MethodPost,
			"/api/hunts",
			`{"title":"Origin test"}`,
			f.token,
			origin,
			"application/json",
		)

		if response.Code != http.StatusForbidden {
			t.Fatal("invalid origin accepted")
		}
	}
}

func TestHuntAPIRejectsControlledFields(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	for _, body := range []string{
		`{"title":"Test","investigator":"Someone else"}`,
		`{"title":"Test","hunt_id":"custom-id"}`,
		`{"title":"Test","revision":99}`,
		`{"title":"Test","status":"closed"}`,
		`{"title":"Test","storage_path":"C:\\Windows"}`,
		`{"title":"Test","created_at":"2020-01-01T00:00:00Z"}`,
	} {
		response := f.valid(
			http.MethodPost, "/api/hunts", body,
		)

		if response.Code != http.StatusBadRequest {
			t.Fatalf("controlled field accepted: %s", body)
		}
	}

	records, err := f.store.List()

	if err != nil || len(records) != 0 {
		t.Fatal("invalid requests created hunts")
	}
}

func TestHuntAPIRejectsMalformedJSON(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	for _, body := range []string{
		"",
		"{",
		"null",
		"[]",
		`{"title":"First","title":"Second"}`,
		`{"title":"First","TITLE":"Second"}`,
		`{"title":"Test"} {}`,
		`{"title":null}`,
		`{"title":42}`,
		`{"title":""}`,
	} {
		response := f.valid(
			http.MethodPost, "/api/hunts", body,
		)

		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid request accepted: %s", body)
		}
	}
}

func TestHuntAPIRequiresProfile(t *testing.T) {
	f := newHuntAPIFixture(t, false, true)

	response := f.valid(
		http.MethodPost,
		"/api/hunts",
		`{"title":"Profile test"}`,
	)

	if response.Code != http.StatusConflict {
		t.Fatal("hunt created without investigator profile")
	}
}

func TestHuntAPIStorageUnavailable(t *testing.T) {
	f := newHuntAPIFixture(t, true, false)

	response := f.valid(
		http.MethodGet, "/api/hunts", "",
	)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatal("unexpected unavailable-storage response")
	}
}

func TestHuntAPICategories(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	response := f.valid(
		http.MethodGet,
		"/api/hunts/categories",
		"",
	)

	var categories []string

	if err := json.Unmarshal(
		response.Body.Bytes(), &categories,
	); err != nil {
		t.Fatal(err)
	}

	if response.Code != http.StatusOK ||
		len(categories) != len(hunt.DefaultCategories()) {
		t.Fatal("incorrect hunt categories")
	}
}

func TestHuntAPIRejectsInvalidContentType(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	response := f.request(
		http.MethodPost,
		"/api/hunts",
		`{"title":"Test"}`,
		f.token,
		"http://"+huntTestHost,
		"text/plain",
	)

	if response.Code != http.StatusUnsupportedMediaType {
		t.Fatal("unsupported content type accepted")
	}
}

func TestHuntAPIRevokedSession(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	f.manager.revokeSession()

	response := f.valid(
		http.MethodGet, "/api/hunts", "",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatal("revoked session accepted")
	}
}

func TestHuntAPIMissingHunt(t *testing.T) {
	f := newHuntAPIFixture(t, true, true)

	response := f.valid(
		http.MethodGet,
		"/api/hunts/invalid-id",
		"",
	)

	if response.Code != http.StatusNotFound {
		t.Fatal("invalid hunt identifier accepted")
	}
}
