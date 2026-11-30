package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedWebAssets(t *testing.T) {
	const expectedHost = "127.0.0.1:12345"

	tests := []struct {
		name        string
		route       string
		file        string
		contentType string
	}{
		{
			name:        "HTML interface",
			route:       "/",
			file:        "web/index.html",
			contentType: "text/html; charset=utf-8",
		},
		{
			name:        "CSS stylesheet",
			route:       "/assets/style.css",
			file:        "web/style.css",
			contentType: "text/css; charset=utf-8",
		},
		{
			name:        "JavaScript",
			route:       "/assets/app.js",
			file:        "web/app.js",
			contentType: "text/javascript; charset=utf-8",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			expected, err := webAssets.ReadFile(tc.file)
			if err != nil {
				t.Fatal("embedded resource unavailable")
			}

			if len(expected) == 0 {
				t.Fatal("embedded resource is empty")
			}

			request := httptest.NewRequest(
				http.MethodGet,
				tc.route,
				nil,
			)

			request.Host = expectedHost

			response := httptest.NewRecorder()

			newTestHTTPServer(
				t, expectedHost,
			).Handler.ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Errorf(
					"status = %d; expected 200",
					response.Code,
				)
			}

			if !bytes.Equal(response.Body.Bytes(), expected) {
				t.Error("served resource differs from embedded resource")
			}

			headers := response.Result().Header

			if headers.Get("Content-Type") != tc.contentType {
				t.Error("incorrect resource content type")
			}

			if headers.Get("Cache-Control") != "no-store" {
				t.Error("missing cache protection")
			}

			if headers.Get("X-Content-Type-Options") != "nosniff" {
				t.Error("missing MIME sniffing protection")
			}

			if headers.Get("Content-Security-Policy") == "" {
				t.Error("missing Content Security Policy")
			}

			if headers.Get("Access-Control-Allow-Origin") != "" {
				t.Error("unexpected cross-origin permission")
			}
		})
	}
}

func TestWebAssetRouteRestrictions(t *testing.T) {
	const expectedHost = "127.0.0.1:12345"

	tests := []struct {
		name           string
		method         string
		path           string
		expectedStatus int
	}{
		{
			name:           "Unknown route",
			method:         http.MethodGet,
			path:           "/unknown",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "Asset directory",
			method:         http.MethodGet,
			path:           "/assets/",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "Internal web directory",
			method:         http.MethodGet,
			path:           "/web/",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "Direct embedded file path",
			method:         http.MethodGet,
			path:           "/web/index.html",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "Unknown asset",
			method:         http.MethodGet,
			path:           "/assets/unknown.js",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "Application source file",
			method:         http.MethodGet,
			path:           "/main.go",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "Git configuration",
			method:         http.MethodGet,
			path:           "/.git/config",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "Environment file",
			method:         http.MethodGet,
			path:           "/.env",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "Encoded directory traversal",
			method:         http.MethodGet,
			path:           "/assets/%2e%2e/main.go",
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "POST to interface",
			method:         http.MethodPost,
			path:           "/",
			expectedStatus: http.StatusMethodNotAllowed,
		},
		{
			name:           "PUT to stylesheet",
			method:         http.MethodPut,
			path:           "/assets/style.css",
			expectedStatus: http.StatusMethodNotAllowed,
		},
		{
			name:           "DELETE JavaScript",
			method:         http.MethodDelete,
			path:           "/assets/app.js",
			expectedStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(
				tc.method,
				tc.path,
				nil,
			)

			request.Host = expectedHost

			response := httptest.NewRecorder()

			newTestHTTPServer(
				t, expectedHost,
			).Handler.ServeHTTP(response, request)

			if response.Code != tc.expectedStatus {
				t.Errorf(
					"status = %d; expected %d",
					response.Code,
					tc.expectedStatus,
				)
			}

			if response.Result().Header.Get(
				"Cache-Control",
			) != "no-store" {
				t.Error("missing cache protection")
			}

			if strings.Contains(
				response.Body.String(),
				"<!DOCTYPE html>",
			) {
				t.Error("rejected route returned application HTML")
			}
		})
	}
}

func TestEmbeddedAssetReadFailure(t *testing.T) {
	handler := embeddedAssetHandler(
		"web/nonexistent.txt",
		"text/plain",
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/",
		nil,
	)

	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Error("incorrect asset failure status")
	}

	if response.Body.String() != "Internal Server Error\n" {
		t.Error("asset failure exposed unexpected information")
	}
}

func TestEmbeddedAssetWriteFailure(t *testing.T) {
	handler := embeddedAssetHandler(
		"web/index.html",
		"text/html; charset=utf-8",
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/",
		nil,
	)

	response := &failingResponseWriter{
		ResponseRecorder: httptest.NewRecorder(),
	}

	handler.ServeHTTP(response, request)
}

func TestEmbeddedIncidentCatalogAsset(t *testing.T) {
	const expectedHost = "127.0.0.1:12345"

	expected, err := webAssets.ReadFile("web/incidents.js")
	if err != nil || len(expected) == 0 {
		t.Fatal("incident catalog asset unavailable")
	}

	request := httptest.NewRequest(
		http.MethodGet, "/assets/incidents.js", nil,
	)

	request.Host = expectedHost
	response := httptest.NewRecorder()

	newTestHTTPServer(
		t, expectedHost,
	).Handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	if !bytes.Equal(response.Body.Bytes(), expected) {
		t.Fatal("embedded asset content mismatch")
	}

	headers := response.Result().Header

	if headers.Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Error("incorrect content type")
	}

	if headers.Get("Cache-Control") != "no-store" {
		t.Error("missing cache protection")
	}

	if headers.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing MIME protection")
	}

	if headers.Get("Content-Security-Policy") == "" {
		t.Error("missing Content Security Policy")
	}

	if headers.Get("Access-Control-Allow-Origin") != "" {
		t.Error("unexpected cross-origin permission")
	}
}

func TestIncidentCatalogAssetRestrictions(t *testing.T) {
	tests := []struct {
		method string
		path   string
		status int
	}{
		{http.MethodPost, "/assets/incidents.js", 405},
		{http.MethodPut, "/assets/incidents.js", 405},
		{http.MethodPatch, "/assets/incidents.js", 405},
		{http.MethodDelete, "/assets/incidents.js", 405},
		{http.MethodGet, "/web/incidents.js", 404},
		{http.MethodGet, "/assets/incidents.js.bak", 404},
	}

	for _, tc := range tests {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			request := httptest.NewRequest(
				tc.method, tc.path, nil,
			)

			request.Host = "127.0.0.1:12345"
			response := httptest.NewRecorder()

			newTestHTTPServer(
				t, request.Host,
			).Handler.ServeHTTP(response, request)

			if response.Code != tc.status {
				t.Errorf("status = %d; expected %d",
					response.Code, tc.status)
			}

			if response.Header().Get("Cache-Control") != "no-store" {
				t.Error("missing cache protection")
			}
		})
	}
}

func TestIncidentCatalogScriptOrder(t *testing.T) {
	content, err := webAssets.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}

	html := string(content)

	catalog := `<script src="/assets/incidents.js" defer></script>`
	app := `<script src="/assets/app.js" defer></script>`

	if strings.Count(html, catalog) != 1 ||
		strings.Count(html, app) != 1 {
		t.Fatal("incorrect script references")
	}

	if strings.Index(html, catalog) >= strings.Index(html, app) {
		t.Fatal("incorrect script initialization order")
	}
}
