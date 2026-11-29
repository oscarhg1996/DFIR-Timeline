package server

import (
	"context"
	"net"
	"net/http"
)

// ApplicationServer manages the HTTP server and
// its associated session lifecycle.
type ApplicationServer struct {
	httpServer   *http.Server
	sessions     *sessionManager
	expectedHost string
}

func NewApplicationServer(
	expectedHost string,
) (*ApplicationServer, error) {
	manager, err := newSessionManager()
	if err != nil {
		return nil, err
	}

	return &ApplicationServer{
		httpServer: newSessionServer(
			expectedHost,
			manager,
		),
		sessions:     manager,
		expectedHost: expectedHost,
	}, nil
}

func (s *ApplicationServer) Serve(
	listener net.Listener,
) error {
	defer s.sessions.revokeSession()

	return s.httpServer.Serve(listener)
}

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
