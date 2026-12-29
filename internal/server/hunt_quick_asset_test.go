package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHuntQuickInputAsset(t *testing.T) {
	mux := http.NewServeMux()
	registerWebRoutes(mux)
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/hunt-quick-input", 200},
		{"POST", "/hunt-quick-input", 405},
		{"GET", "/web/hunt-quick-input.html", 404},
	} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(tc.method, tc.path, nil))
		if response.Code != tc.status {
			t.Fatalf("%s %s: got %d, want %d", tc.method, tc.path, response.Code, tc.status)
		}
		if tc.status == 200 {
			body := response.Body.String()
			for _, required := range []string{"hunt-quick-form-host", "/assets/hunt-workflow.js", "connect-src 'none'", "form-action 'none'"} {
				if !strings.Contains(body, required) {
					t.Fatalf("missing %s", required)
				}
			}
			if strings.Contains(body, "/assets/app.js") {
				t.Fatal("quick input must not load authentication controller")
			}
		}
	}
}
