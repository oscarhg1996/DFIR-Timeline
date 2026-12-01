package server

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRestartCoordinatorAcceptsRestart(t *testing.T) {
	coordinator := newRestartCoordinator()

	if !coordinator.beginOperation() {
		t.Fatal("initial operation rejected")
	}

	defer coordinator.endOperation()

	if !coordinator.requestRestart() {
		t.Fatal("restart was rejected")
	}

	select {
	case <-coordinator.requestedSignal():
	default:
		t.Fatal("restart signal not delivered")
	}
}

func TestRestartCoordinatorRejectsActiveOperations(t *testing.T) {
	coordinator := newRestartCoordinator()

	coordinator.beginOperation()
	coordinator.beginOperation()

	if coordinator.requestRestart() {
		t.Fatal("restart accepted during active operation")
	}

	select {
	case <-coordinator.requestedSignal():
		t.Fatal("unexpected restart signal")
	default:
	}

	coordinator.endOperation()

	if !coordinator.requestRestart() {
		t.Fatal("restart rejected after operation completed")
	}

	coordinator.endOperation()
}

func TestRestartCoordinatorRejectsDuplicateRestart(t *testing.T) {
	coordinator := newRestartCoordinator()

	coordinator.beginOperation()
	defer coordinator.endOperation()

	if !coordinator.requestRestart() {
		t.Fatal("initial restart rejected")
	}

	if coordinator.requestRestart() {
		t.Fatal("duplicate restart accepted")
	}
}

func TestRestartCoordinatorBlocksNewOperations(t *testing.T) {
	coordinator := newRestartCoordinator()

	coordinator.beginOperation()

	if !coordinator.requestRestart() {
		t.Fatal("restart rejected")
	}

	coordinator.endOperation()

	if coordinator.beginOperation() {
		t.Fatal("new operation accepted during restart")
	}
}

func TestRestartCoordinatorRequiresActiveRequest(t *testing.T) {
	coordinator := newRestartCoordinator()

	if coordinator.requestRestart() {
		t.Fatal("restart accepted without active request")
	}
}

func TestRestartCoordinatorHTTPGuard(t *testing.T) {
	coordinator := newRestartCoordinator()

	calls := 0

	handler := coordinator.guard(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.WriteHeader(http.StatusOK)
			},
		),
	)

	request := httptest.NewRequest(
		"GET", "/", nil,
	)

	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK || calls != 1 {
		t.Fatal("normal request rejected")
	}

	coordinator.beginOperation()

	if !coordinator.requestRestart() {
		t.Fatal("restart rejected")
	}

	coordinator.endOperation()

	response = httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable ||
		calls != 1 {
		t.Fatal("request reached handler during restart")
	}
}

func TestRestartCoordinatorConcurrentRequests(t *testing.T) {
	coordinator := newRestartCoordinator()

	coordinator.beginOperation()
	defer coordinator.endOperation()

	var accepted atomic.Int32
	var workers sync.WaitGroup

	for i := 0; i < 20; i++ {
		workers.Add(1)

		go func() {
			defer workers.Done()

			if coordinator.requestRestart() {
				accepted.Add(1)
			}
		}()
	}

	workers.Wait()

	if accepted.Load() != 1 {
		t.Fatal("multiple restart requests accepted")
	}
}

func TestRestartCoordinatorTracksCompletedRequests(t *testing.T) {
	coordinator := newRestartCoordinator()

	handler := coordinator.guard(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			},
		),
	)

	for i := 0; i < 10; i++ {
		handler.ServeHTTP(
			httptest.NewRecorder(),
			httptest.NewRequest("GET", "/", nil),
		)
	}

	coordinator.mu.Lock()
	active := coordinator.active
	coordinator.mu.Unlock()

	if active != 0 {
		t.Fatal("completed requests remain active")
	}
}
