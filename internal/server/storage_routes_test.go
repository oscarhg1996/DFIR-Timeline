package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"github.com/oscarhg1996/DFIR-Timeline/internal/storageconfig"
)

const storageTestHost = "127.0.0.1:49152"
const storageTestOrigin = "http://" + storageTestHost

type storageHTTPFixture struct {
	profileStore *profile.Store
	handler      http.Handler
	manager      *sessionManager
	settings     *storageSettings
	configStore  *storageconfig.Store
	token        string
	directory    string
}

func newStorageHTTPFixture(
	t *testing.T,
	configuredProfile bool,
	picker func() (string, error),
) *storageHTTPFixture {
	t.Helper()

	profileStore, err := profile.NewStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	if configuredProfile {
		if _, err := profileStore.Create(
			"Synthetic", "Investigator", "1234",
		); err != nil {
			t.Fatal(err)
		}
	}

	configStore, err := storageconfig.NewStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	manager, err := newSessionManager()

	if err != nil {
		t.Fatal(err)
	}

	token, err := manager.exchangeLaunchToken(
		manager.launchToken,
	)

	if err != nil {
		t.Fatal(err)
	}

	directory := t.TempDir()

	if picker == nil {
		picker = func() (string, error) {
			return directory, nil
		}
	}

	controller := newStorageSelectionController(
		picker,
		func(string) error {
			return nil
		},
		manager.verifySession,
	)

	active := storageconfig.Default()

	defaultDirectory := filepath.Join(
		t.TempDir(), "Default",
	)

	settings := &storageSettings{
		selection: controller,
		load:      configStore.Load,
		save:      configStore.Save,
		validate: func(string) error {
			return nil
		},
		activeConfig:     &active,
		activeDirectory:  defaultDirectory,
		defaultDirectory: defaultDirectory,
		available:        true,
	}

	mux := http.NewServeMux()

	registerStorageRoutes(
		mux,
		manager,
		profileStore,
		settings,
		storageTestOrigin,
	)

	t.Cleanup(func() {
		controller.shutdown()
		manager.shutdown()
	})

	return &storageHTTPFixture{
		profileStore: profileStore,
		handler: newHTTPServer(
			storageTestHost, mux,
		).Handler,
		manager:     manager,
		settings:    settings,
		configStore: configStore,
		token:       token,
		directory:   directory,
	}
}

func (f *storageHTTPFixture) request(
	method string,
	path string,
	token string,
	origin string,
	body string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method,
		storageTestOrigin+path,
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

	if method == http.MethodPost {
		request.Header.Set(
			"Content-Type", "application/json",
		)
	}

	response := httptest.NewRecorder()

	f.handler.ServeHTTP(response, request)

	return response
}

func expectStorageHTTPStatus(
	t *testing.T,
	response *httptest.ResponseRecorder,
	expected int,
) {
	t.Helper()

	if response.Code != expected {
		t.Fatalf(
			"expected HTTP %d, received %d: %s",
			expected,
			response.Code,
			response.Body.String(),
		)
	}
}

func TestStorageHTTPRequiresAuthentication(t *testing.T) {
	fixture := newStorageHTTPFixture(t, true, nil)

	routes := []struct {
		method string
		path   string
	}{
		{"GET", "/api/storage"},
		{"GET", "/api/storage/selection"},
		{"POST", "/api/storage/select"},
		{"POST", "/api/storage/confirm"},
		{"POST", "/api/storage/default"},
	}

	for _, route := range routes {
		t.Run(route.method+route.path, func(t *testing.T) {
			for _, token := range []string{
				"",
				strings.Repeat("a", encodedTokenLength),
			} {
				response := fixture.request(
					route.method,
					route.path,
					token,
					storageTestOrigin,
					"{}",
				)

				expectStorageHTTPStatus(
					t, response, http.StatusUnauthorized,
				)
			}
		})
	}
}

func TestStorageHTTPRequiresProfile(t *testing.T) {
	fixture := newStorageHTTPFixture(t, false, nil)

	for _, path := range []string{
		"/api/storage",
		"/api/storage/selection",
	} {
		response := fixture.request(
			"GET", path, fixture.token, "", "",
		)

		expectStorageHTTPStatus(
			t, response, http.StatusConflict,
		)
	}

	for _, path := range []string{
		"/api/storage/select",
		"/api/storage/confirm",
		"/api/storage/default",
	} {
		response := fixture.request(
			"POST",
			path,
			fixture.token,
			storageTestOrigin,
			"{}",
		)

		expectStorageHTTPStatus(
			t, response, http.StatusConflict,
		)
	}
}

func TestStorageHTTPRequiresExactOrigin(t *testing.T) {
	fixture := newStorageHTTPFixture(t, true, nil)

	for _, path := range []string{
		"/api/storage/select",
		"/api/storage/confirm",
		"/api/storage/default",
	} {
		for _, origin := range []string{
			"",
			"http://localhost:49152",
			"https://example.invalid",
		} {
			response := fixture.request(
				"POST",
				path,
				fixture.token,
				origin,
				"{}",
			)

			expectStorageHTTPStatus(
				t, response, http.StatusForbidden,
			)
		}
	}
}

func TestStorageHTTPRejectsInvalidRequests(t *testing.T) {
	fixture := newStorageHTTPFixture(t, true, nil)

	cases := []struct {
		name     string
		path     string
		body     string
		expected int
	}{
		{
			"arbitrary directory",
			"/api/storage/select",
			`{"directory":"C:\\Unauthorized"}`,
			400,
		},
		{
			"directory in confirmation",
			"/api/storage/confirm",
			`{"confirm":true,"directory":"C:\\Unauthorized"}`,
			400,
		},
		{
			"directory in default reset",
			"/api/storage/default",
			`{"confirm":true,"directory":"C:\\Unauthorized"}`,
			400,
		},
		{
			"duplicate confirmation",
			"/api/storage/default",
			`{"confirm":false,"confirm":true}`,
			400,
		},
		{
			"ambiguous property casing",
			"/api/storage/default",
			`{"confirm":true,"CONFIRM":false}`,
			400,
		},
		{
			"null confirmation",
			"/api/storage/default",
			`{"confirm":null}`,
			400,
		},
		{
			"missing approval",
			"/api/storage/default",
			`{}`,
			400,
		},
		{
			"false approval",
			"/api/storage/default",
			`{"confirm":false}`,
			400,
		},
		{
			"missing selection identifier",
			"/api/storage/confirm",
			`{"confirm":true}`,
			400,
		},
		{
			"invalid selection identifier",
			"/api/storage/confirm",
			`{"confirm":true,"selection_id":"invalid"}`,
			400,
		},
		{
			"invalid JSON",
			"/api/storage/select",
			`{`,
			400,
		},
		{
			"trailing JSON",
			"/api/storage/select",
			`{}{}`,
			400,
		},
		{
			"array instead of object",
			"/api/storage/select",
			`[]`,
			400,
		},
		{
			"oversized request",
			"/api/storage/select",
			strings.Repeat(" ", maxStorageRequestSize+1),
			413,
		},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			response := fixture.request(
				"POST",
				item.path,
				fixture.token,
				storageTestOrigin,
				item.body,
			)

			expectStorageHTTPStatus(
				t, response, item.expected,
			)
		})
	}

	config, err := fixture.configStore.Load()

	if err != nil || config != storageconfig.Default() {
		t.Fatal("invalid requests modified configuration")
	}

	if fixture.settings.selection.selectionStatus(
		fixture.token,
	).State != "idle" {
		t.Fatal("invalid request started directory selection")
	}
}

func TestStorageHTTPSelectionAndConfirmation(t *testing.T) {
	fixture := newStorageHTTPFixture(t, true, nil)

	response := fixture.request(
		"POST",
		"/api/storage/select",
		fixture.token,
		storageTestOrigin,
		"{}",
	)

	expectStorageHTTPStatus(t, response, 202)

	var started storageSelectionStatus

	if err := json.Unmarshal(
		response.Body.Bytes(), &started,
	); err != nil {
		t.Fatal(err)
	}

	if started.State != "selecting" ||
		started.ID == "" ||
		started.Directory != "" {
		t.Fatal("invalid selection start response")
	}

	waitForStorageSelection(
		t, fixture.settings.selection,
	)

	response = fixture.request(
		"GET",
		"/api/storage/selection",
		fixture.token,
		"",
		"",
	)

	expectStorageHTTPStatus(t, response, 200)

	var selection storageSelectionStatus

	if err := json.Unmarshal(
		response.Body.Bytes(), &selection,
	); err != nil {
		t.Fatal(err)
	}

	if selection.State != "ready" ||
		selection.ID != started.ID ||
		selection.Directory != fixture.directory {
		t.Fatal("incorrect directory selection")
	}

	before, err := fixture.configStore.Load()

	if err != nil || before != storageconfig.Default() {
		t.Fatal("selection saved without confirmation")
	}

	body, err := json.Marshal(
		storageConfirmationRequest{
			SelectionID: selection.ID,
			Confirm:     false,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	response = fixture.request(
		"POST",
		"/api/storage/confirm",
		fixture.token,
		storageTestOrigin,
		string(body),
	)

	expectStorageHTTPStatus(t, response, 400)

	body, err = json.Marshal(
		storageConfirmationRequest{
			SelectionID: selection.ID,
			Confirm:     true,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	response = fixture.request(
		"POST",
		"/api/storage/confirm",
		fixture.token,
		storageTestOrigin,
		string(body),
	)

	expectStorageHTTPStatus(t, response, 200)

	var status storageSettingsResponse

	if err := json.Unmarshal(
		response.Body.Bytes(), &status,
	); err != nil {
		t.Fatal(err)
	}

	if status.Configured == nil ||
		status.Configured.Mode != storageconfig.ModeCustom ||
		status.Configured.Directory != fixture.directory ||
		!status.RestartRequired ||
		!status.Available ||
		status.ConfigurationError ||
		status.ActiveDirectory != fixture.settings.defaultDirectory {
		t.Fatalf("incorrect storage status: %+v", status)
	}

	persisted, err := fixture.configStore.Load()

	if err != nil || persisted != *status.Configured {
		t.Fatal("configuration was not persisted")
	}

	response = fixture.request(
		"POST",
		"/api/storage/confirm",
		fixture.token,
		storageTestOrigin,
		string(body),
	)

	expectStorageHTTPStatus(t, response, 409)

	response = fixture.request(
		"POST",
		"/api/storage/default",
		fixture.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, 200)

	persisted, err = fixture.configStore.Load()

	if err != nil || persisted != storageconfig.Default() {
		t.Fatal("default reset was not persisted")
	}
}

func TestStorageHTTPRejectsConcurrentSelection(t *testing.T) {
	release := make(chan struct{})

	fixture := newStorageHTTPFixture(
		t,
		true,
		func() (string, error) {
			<-release
			return "", nil
		},
	)

	defer func() {
		close(release)
		waitForStorageSelection(
			t, fixture.settings.selection,
		)
	}()

	response := fixture.request(
		"POST",
		"/api/storage/select",
		fixture.token,
		storageTestOrigin,
		"{}",
	)

	expectStorageHTTPStatus(t, response, 202)

	response = fixture.request(
		"POST",
		"/api/storage/select",
		fixture.token,
		storageTestOrigin,
		"{}",
	)

	expectStorageHTTPStatus(t, response, 409)

	response = fixture.request(
		"POST",
		"/api/storage/default",
		fixture.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, 409)
}

func TestStorageHTTPPollingIsPassive(t *testing.T) {
	fixture := newStorageHTTPFixture(t, true, nil)

	fixture.manager.mu.Lock()
	before := fixture.manager.sessionLastUsed
	fixture.manager.mu.Unlock()

	for i := 0; i < 3; i++ {
		for _, path := range []string{
			"/api/storage",
			"/api/storage/selection",
		} {
			response := fixture.request(
				"GET", path, fixture.token, "", "",
			)

			expectStorageHTTPStatus(t, response, 200)
		}
	}

	fixture.manager.mu.Lock()
	after := fixture.manager.sessionLastUsed
	fixture.manager.mu.Unlock()

	if !before.Equal(after) {
		t.Fatal("storage polling extended session lifetime")
	}
}

func TestStorageHTTPRejectsRevokedSession(t *testing.T) {
	fixture := newStorageHTTPFixture(t, true, nil)

	fixture.manager.revokeSession()

	response := fixture.request(
		"POST",
		"/api/storage/default",
		fixture.token,
		storageTestOrigin,
		`{"confirm":true}`,
	)

	expectStorageHTTPStatus(t, response, 401)
}
