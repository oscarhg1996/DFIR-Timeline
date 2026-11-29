package server

import (
	"context"
	"net"
	"net/http"
)

// ApplicationServer owns the HTTP server and its
// associated session security state.
type ApplicationServer struct {
	httpServer *http.Server
	sessions   *sessionManager
}

// NewApplicationServer initializes a session-enabled
// application server.
func NewApplicationServer(
	expectedHost string,
) (*ApplicationServer, error) {
	manager, err := newSessionManager()
	if err != nil {
		return nil, err
	}

	return &ApplicationServer{
		httpServer: newSessionServer(expectedHost, manager),
		sessions:   manager,
	}, nil
}

// Serve starts accepting HTTP requests.
func (s *ApplicationServer) Serve(
	listener net.Listener,
) error {
	defer s.sessions.revokeSession()

	return s.httpServer.Serve(listener)
}

// Shutdown revokes credentials and gracefully
// shuts down the HTTP server.
func (s *ApplicationServer) Shutdown(
	ctx context.Context,
) error {
	s.sessions.revokeSession()

	if err := s.httpServer.Shutdown(ctx); err != nil {
		s.httpServer.Close()
		return err
	}

	return nil
}
