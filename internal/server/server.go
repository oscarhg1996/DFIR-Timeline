package server

import (
	"net"
	"net/http"
	"time"
)

// NewListener creates an IPv4 loopback-only listener.
func NewListener() (net.Listener, error) {
	return net.Listen("tcp4", "127.0.0.1:0")
}

// New creates the basic application HTTP server.
func New(expectedHost string) *http.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", healthHandler)

	return newHTTPServer(expectedHost, mux)
}

// newSessionServer creates an HTTP server with
// session exchange and protected endpoints.
func newSessionServer(
	expectedHost string,
	manager *sessionManager,
) *http.Server {
	mux := http.NewServeMux()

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
		requireSession(
			manager,
			http.HandlerFunc(sessionStatusHandler),
		),
	)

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
