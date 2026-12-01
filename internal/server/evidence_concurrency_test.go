package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type pausedEvidenceBody struct {
	io.ReadCloser
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (r *pausedEvidenceBody) Read(p []byte) (int, error) {
	r.once.Do(func() {
		close(r.started)
		<-r.release
	})

	return r.ReadCloser.Read(p)
}

func TestEvidenceConcurrencyUploadGate(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	first := evidenceBoundaryRequest(
		t, f, path+"/events",
		timelineInput(initial),
		[]int64{8192},
		false,
	)

	paused := &pausedEvidenceBody{
		ReadCloser: first.Body,
		started:    make(chan struct{}),
		release:    make(chan struct{}),
	}

	first.Body = paused

	var once sync.Once

	release := func() {
		once.Do(func() {
			close(paused.release)
		})
	}

	firstResponse := httptest.NewRecorder()
	firstDone := make(chan struct{})

	go func() {
		defer close(firstDone)

		f.app.httpServer.Handler.ServeHTTP(
			firstResponse, first,
		)
	}()

	defer func() {
		release()
		<-firstDone
	}()

	select {
	case <-paused.started:
	case <-time.After(5 * time.Second):
		t.Fatal("first upload did not start")
	}

	second := evidenceBoundaryRequest(
		t, f, path+"/events",
		timelineInput(initial),
		[]int64{8192},
		false,
	)

	secondResponse := httptest.NewRecorder()
	secondDone := make(chan struct{})

	go func() {
		defer close(secondDone)

		f.app.httpServer.Handler.ServeHTTP(
			secondResponse, second,
		)
	}()

	defer func() {
		release()
		<-secondDone
	}()

	select {
	case <-secondDone:
	case <-time.After(5 * time.Second):
		t.Fatal("concurrent upload was not rejected promptly")
	}

	requireUpdateStatus(
		t, secondResponse,
		http.StatusTooManyRequests,
	)

	release()

	select {
	case <-firstDone:
	case <-time.After(10 * time.Second):
		t.Fatal("first upload did not finish")
	}

	added := decodeTimelineResponse(
		t, firstResponse,
		http.StatusCreated,
	)

	if len(added.Events) != 1 {
		t.Fatal("unexpected event count")
	}

	next := evidenceBoundaryRequest(
		t, f, path+"/events",
		timelineInput(added),
		[]int64{1024},
		false,
	)

	nextResponse := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		nextResponse, next,
	)

	current := decodeTimelineResponse(
		t, nextResponse,
		http.StatusCreated,
	)

	if len(current.Events) != 2 {
		t.Fatal("upload gate was not released")
	}
}

func TestEvidenceConcurrencyStagingCleanup(t *testing.T) {
	stagingRoot := t.TempDir()

	t.Setenv("TEMP", stagingRoot)
	t.Setenv("TMP", stagingRoot)
	t.Setenv("TMPDIR", stagingRoot)

	if filepath.Clean(os.TempDir()) !=
		filepath.Clean(stagingRoot) {
		t.Fatal("isolated temporary directory not active")
	}

	f := newIncidentCreationFixture(t, true)
	path := "/api/incidents/" + f.record.ID

	initial := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	assertClean := func() {
		t.Helper()

		entries, err := filepath.Glob(
			filepath.Join(
				stagingRoot,
				"dfir-evidence-staging-*",
			),
		)

		if err != nil {
			t.Fatal(err)
		}

		if len(entries) != 0 {
			t.Fatalf(
				"temporary evidence directories remain: %v",
				entries,
			)
		}
	}

	interrupted := evidenceBoundaryRequest(
		t, f, path+"/events",
		timelineInput(initial),
		[]int64{8192},
		true,
	)

	response := httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		response, interrupted,
	)

	requireUpdateStatus(
		t, response,
		http.StatusBadRequest,
	)

	assertClean()

	valid := evidenceBoundaryRequest(
		t, f, path+"/events",
		timelineInput(initial),
		[]int64{8192},
		false,
	)

	response = httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		response, valid,
	)

	added := decodeTimelineResponse(
		t, response,
		http.StatusCreated,
	)

	assertClean()

	stale := evidenceBoundaryRequest(
		t, f, path+"/events",
		timelineInput(initial),
		[]int64{1024},
		false,
	)

	response = httptest.NewRecorder()

	f.app.httpServer.Handler.ServeHTTP(
		response, stale,
	)

	requireUpdateStatus(
		t, response,
		http.StatusConflict,
	)

	assertClean()

	current := decodeTimelineResponse(
		t,
		timelineHTTP(f, "GET", path+"/timeline", ""),
		http.StatusOK,
	)

	if current.VersionToken != added.VersionToken {
		t.Fatal("stale upload modified timeline")
	}
}

func TestEvidenceConcurrencyCommitLock(t *testing.T) {
	f := newIncidentCreationFixture(t, true)
	manager := f.app.sessions

	err := manager.commitEvidence(
		context.Background(),
		f.token,
		func() error {
			if manager.mu.TryLock() {
				manager.mu.Unlock()
				t.Error("persistence callback lacks session lock")
			}

			return nil
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if !manager.mu.TryLock() {
		t.Fatal("session lock was not released")
	}

	manager.mu.Unlock()

	manager.revokeSession()

	if manager.verifySession(f.token) {
		t.Fatal("revoked session remains authorized")
	}
}
