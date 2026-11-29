package server

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// newTestHTTPServer initializes the production application
// server for isolated HTTP handler testing.
func newTestHTTPServer(
	t *testing.T,
	expectedHost string,
) *http.Server {
	t.Helper()

	app, err := NewApplicationServer(expectedHost)
	if err != nil {
		t.Fatal("test server initialization failed")
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if err := app.Shutdown(ctx); err != nil {
			t.Error("test server shutdown failed")
		}
	})

	return app.httpServer
}
