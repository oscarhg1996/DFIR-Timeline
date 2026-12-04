package server

import (
	"context"
	"errors"
	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"github.com/oscarhg1996/DFIR-Timeline/internal/tagbank"
	"net"
	"net/http"
)

var errInvalidListener = errors.New(
	"invalid application listener",
)

// ApplicationServer manages the HTTP server and
// its associated session lifecycle.
type ApplicationServer struct {
	httpServer   *http.Server
	sessions     *sessionManager
	expectedHost string
	storage      *storageSettings
}

func NewApplicationServer(
	expectedHost string,
) (*ApplicationServer, error) {
	return newApplicationServer(expectedHost, nil)
}

// NewApplicationServerWithProfile enables persistent
// investigator profile functionality.
func NewApplicationServerWithProfile(
	expectedHost string,
	store *profile.Store,
) (*ApplicationServer, error) {
	if store == nil {
		return nil, errors.New("profile store unavailable")
	}

	return newApplicationServer(expectedHost, store)
}

// NewApplicationServerWithWorkspace enables investigator
// profile and incident management functionality.
// The caller retains ownership of both stores.
func NewApplicationServerWithWorkspace(
	expectedHost string,
	profileStore *profile.Store,
	incidentStore *incident.Store,
) (*ApplicationServer, error) {
	if profileStore == nil {
		return nil, errors.New("profile store unavailable")
	}

	return newWorkspaceApplicationServer(expectedHost, profileStore, incidentStore, true)
}

func newApplicationServer(
	expectedHost string,
	store *profile.Store,
) (*ApplicationServer, error) {
	return newWorkspaceApplicationServer(expectedHost, store, nil, false)
}

func newWorkspaceApplicationServer(
	expectedHost string,
	store *profile.Store,
	incidentStore *incident.Store,
	enableIncidents bool,
	options ...StorageOptions,
) (*ApplicationServer, error) {
	manager, err := newSessionManager()
	if err != nil {
		return nil, err
	}

	var settings *storageSettings

	if len(options) > 1 {
		return nil, errors.New("multiple storage configurations")
	}

	if len(options) == 1 {
		settings, err = newStorageSettings(
			options[0],
			manager,
			incidentStore,
		)

		if err != nil {
			manager.shutdown()
			return nil, err
		}
	}

	if settings != nil {
		settings.diagnostics = options[0].Diagnostics

		settings.tags, err = tagbank.NewStore(
			options[0].ConfigDirectory,
		)

		if err != nil {
			manager.shutdown()
			return nil, err
		}
	}

	return &ApplicationServer{
		storage:      settings,
		httpServer:   newWorkspaceSessionServer(expectedHost, manager, store, incidentStore, enableIncidents, settings),
		sessions:     manager,
		expectedHost: expectedHost,
	}, nil
}

// validateListener verifies that the actual listener
// matches the application's configured loopback address.
func (s *ApplicationServer) validateListener(
	listener net.Listener,
) error {
	tcpListener, ok := listener.(*net.TCPListener)
	if !ok || tcpListener == nil {
		return errInvalidListener
	}

	address, ok := tcpListener.Addr().(*net.TCPAddr)
	if !ok || address == nil {
		return errInvalidListener
	}

	return s.validateListenerAddress(address)
}

func (s *ApplicationServer) validateListenerAddress(
	address *net.TCPAddr,
) error {
	if address == nil {
		return errInvalidListener
	}

	if !address.IP.Equal(net.IPv4(127, 0, 0, 1)) {
		return errInvalidListener
	}

	if address.Port < 1 || address.Port > 65535 {
		return errInvalidListener
	}

	if address.String() != s.expectedHost {
		return errInvalidListener
	}

	return nil
}

// Serve validates the listener before accepting requests.
// Credentials are revoked whenever Serve terminates.
func (s *ApplicationServer) Serve(
	listener net.Listener,
) error {
	defer s.shutdownStorageAndSessions()

	if err := s.validateListener(listener); err != nil {
		return err
	}

	return s.httpServer.Serve(listener)
}

// Shutdown revokes credentials and gracefully stops
// the application HTTP server.
func (s *ApplicationServer) Shutdown(
	ctx context.Context,
) error {
	s.shutdownStorageAndSessions()

	if err := s.httpServer.Shutdown(ctx); err != nil {
		s.httpServer.Close()
		return err
	}

	return nil
}

// NewApplicationServerWithStorageSettings enables the
// investigation workspace and persistent storage settings.
func NewApplicationServerWithStorageSettings(
	expectedHost string,
	profileStore *profile.Store,
	incidentStore *incident.Store,
	options StorageOptions,
) (*ApplicationServer, error) {
	if profileStore == nil {
		return nil, errors.New("profile store unavailable")
	}

	return newWorkspaceApplicationServer(
		expectedHost,
		profileStore,
		incidentStore,
		true,
		options,
	)
}

func (s *ApplicationServer) shutdownStorageAndSessions() {
	s.sessions.shutdown()

	if s.storage != nil &&
		s.storage.selection != nil {
		s.storage.selection.shutdown()
	}
}

// RestartRequested signals an accepted application restart.
// A nil channel disables restart for legacy servers.
func (s *ApplicationServer) RestartRequested() <-chan struct{} {
	if s.storage == nil || s.storage.restart == nil {
		return nil
	}

	return s.storage.restart.requestedSignal()
}

// ExitRequested reports whether the accepted lifecycle
// request terminates the application instead of restarting.
func (s *ApplicationServer) ExitRequested() bool {
	return s.storage != nil &&
		s.storage.restart != nil &&
		s.storage.restart.isExitRequested()
}
