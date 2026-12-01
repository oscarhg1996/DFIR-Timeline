package server

import (
	"net/http"
	"sync"
)

// restartCoordinator prevents new HTTP operations
// from entering the application during a restart.
type restartCoordinator struct {
	mu sync.Mutex

	active    int
	requested bool
	exiting   bool
	signal    chan struct{}
}

func newRestartCoordinator() *restartCoordinator {
	return &restartCoordinator{
		signal: make(chan struct{}),
	}
}

func (s *restartCoordinator) beginOperation() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.requested {
		return false
	}

	s.active++

	return true
}

func (s *restartCoordinator) endOperation() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.active--
}

// requestRestart accepts a restart only when the
// restart request itself is the sole active request.
func (s *restartCoordinator) requestRestart() bool {
	return s.requestLifecycle(false)
}

func (s *restartCoordinator) requestExit() bool {
	return s.requestLifecycle(true)
}

func (s *restartCoordinator) isExitRequested() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.requested && s.exiting
}

func (s *restartCoordinator) requestLifecycle(exit bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.requested || s.active != 1 {
		return false
	}

	s.requested = true
	s.exiting = exit
	close(s.signal)

	return true
}

func (s *restartCoordinator) requestedSignal() <-chan struct{} {
	return s.signal
}

// guard tracks requests and prevents new operations
// after a restart has been accepted.
func (s *restartCoordinator) guard(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if !s.beginOperation() {
				w.Header().Set("Cache-Control", "no-store")

				http.Error(
					w,
					"Application stopping",
					http.StatusServiceUnavailable,
				)

				return
			}

			defer s.endOperation()

			next.ServeHTTP(w, r)
		},
	)
}
