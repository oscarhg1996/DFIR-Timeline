package server

import (
	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"net"
	"net/http"
	"time"
)

// NewListener creates an IPv4 loopback-only listener.
func NewListener() (net.Listener, error) {
	return net.Listen("tcp4", "127.0.0.1:0")
}

// newSessionServer creates an HTTP server with
// frontend assets, session exchange and protected endpoints.
func newSessionServer(
	expectedHost string,
	manager *sessionManager,
) *http.Server {
	return newProfileSessionServer(
		expectedHost,
		manager,
		nil,
	)
}

func newProfileSessionServer(
	expectedHost string,
	manager *sessionManager,
	store *profile.Store,
) *http.Server {
	return newWorkspaceSessionServer(
		expectedHost, manager, store, nil, false,
	)
}

func newWorkspaceSessionServer(
	expectedHost string,
	manager *sessionManager,
	store *profile.Store,
	incidentStore *incident.Store,
	enableIncidents bool,
	settings ...*storageSettings,
) *http.Server {
	mux := http.NewServeMux()

	registerWebRoutes(mux)

	mux.HandleFunc("GET /health", healthHandler)

	mux.Handle(
		"POST /api/session/exchange",
		launchExchangeHandler(
			manager,
			"http://"+expectedHost,
		),
	)

	mux.Handle(
		"GET /api/session/status",
		requirePassiveSession(
			manager,
			http.HandlerFunc(sessionStatusHandler),
		),
	)

	mux.HandleFunc(
		"POST /api/session/activity",
		sessionActivityHandler(
			manager,
			"http://"+expectedHost,
		),
	)

	if store != nil {
		registerProfileRoutes(
			mux,
			manager,
			store,
			"http://"+expectedHost,
		)
	}

	if enableIncidents {
		registerReportRoutes(
			mux,
			manager,
			incidentStore,
			store,
			"http://"+expectedHost,
		)

		registerIncidentRoutes(
			mux,
			manager,
			incidentStore,
			store,
			"http://"+expectedHost,
		)
	}

	if len(settings) == 1 && settings[0] != nil {
		registerHuntRoutes(
			mux,
			manager,
			settings[0].hunts,
			store,
			"http://"+expectedHost,
		)

		registerDiagnosticRoutes(
			mux,
			manager,
			settings[0].diagnostics,
			"http://"+expectedHost,
		)

		registerTagRoutes(
			mux,
			manager,
			settings[0].tags,
			"http://"+expectedHost,
		)

		registerStorageRoutes(
			mux,
			manager,
			store,
			settings[0],
			"http://"+expectedHost,
		)
	}

	if len(settings) == 1 &&
		settings[0] != nil &&
		settings[0].restart != nil {
		coordinator := settings[0].restart

		registerRestartRoutes(
			mux,
			manager,
			store,
			settings[0],
			coordinator,
			"http://"+expectedHost,
		)

		return newHTTPServer(
			expectedHost,
			coordinator.guard(
				diagnosticOperations(
					settings[0].diagnostics,
					mux,
				),
			),
		)
	}

	return newHTTPServer(expectedHost, mux)
}

// newHTTPServer applies common HTTP security controls
// and resource limits to the application server.
func newHTTPServer(
	expectedHost string,
	handler http.Handler,
) *http.Server {
	return &http.Server{
		Handler: securityHeaders(
			validateHost(
				expectedHost,
				validateOrigin(
					"http://"+expectedHost,
					handler,
				),
			),
		),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    16 * 1024,
	}
}

// healthHandler returns the application's health status.
func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"ok"}`))
}
