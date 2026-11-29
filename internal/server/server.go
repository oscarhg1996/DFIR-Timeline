package server

import (
	"net"
	"net/http"
	"time"
)

// NewListener creates an IPv4 loopback-only listener.
// Port 0 allows the operating system to select an available port.
func NewListener() (net.Listener, error) {
	return net.Listen("tcp4", "127.0.0.1:0")
}

// New creates the initial application HTTP server.
func New(expectedHost string) *http.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", healthHandler)

	return &http.Server{
		Handler: validateHost(
			expectedHost,
			validateOrigin("http://"+expectedHost, mux),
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
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"ok"}`))
}
