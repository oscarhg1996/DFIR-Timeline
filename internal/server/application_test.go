package server

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestApplicationServerInitialization(t *testing.T) {
	app, err := NewApplicationServer("127.0.0.1:12345")
	if err != nil {
		t.Fatal("application server initialization failed")
	}

	if app.httpServer == nil {
		t.Fatal("HTTP server was not initialized")
	}

	if app.sessions == nil {
		t.Fatal("session manager was not initialized")
	}

	if len(app.sessions.launchToken) != encodedTokenLength {
		t.Error("invalid initial launch credential")
	}

	if app.sessions.sessionToken != "" {
		t.Error("session exists before authorization")
	}
}

func TestApplicationServerCredentialIsolation(t *testing.T) {
	first, err := NewApplicationServer("127.0.0.1:12345")
	if err != nil {
		t.Fatal("first server initialization failed")
	}

	second, err := NewApplicationServer("127.0.0.1:12346")
	if err != nil {
		t.Fatal("second server initialization failed")
	}

	if first.sessions == second.sessions {
		t.Fatal("application instances share session state")
	}

	if tokensMatch(
		first.sessions.launchToken,
		second.sessions.launchToken,
	) {
		t.Error("application instances share launch credentials")
	}

	token, err := first.sessions.exchangeLaunchToken(
		first.sessions.launchToken,
	)
	if err != nil {
		t.Fatal("session exchange failed")
	}

	if second.sessions.validateSession(token) {
		t.Error("session accepted by another application instance")
	}

	if !first.sessions.validateSession(token) {
		t.Error("session rejected by its owning instance")
	}
}

func TestApplicationShutdownRevokesLaunchToken(t *testing.T) {
	app, err := NewApplicationServer("127.0.0.1:12345")
	if err != nil {
		t.Fatal("application initialization failed")
	}

	launchToken := app.sessions.launchToken

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	if err := app.Shutdown(ctx); err != nil {
		t.Fatal("application shutdown failed")
	}

	if _, err := app.sessions.exchangeLaunchToken(
		launchToken,
	); !errors.Is(err, errInvalidLaunchToken) {
		t.Error("launch credential remained valid after shutdown")
	}
}

func TestApplicationShutdownRevokesSession(t *testing.T) {
	app, err := NewApplicationServer("127.0.0.1:12345")
	if err != nil {
		t.Fatal("application initialization failed")
	}

	token, err := app.sessions.exchangeLaunchToken(
		app.sessions.launchToken,
	)
	if err != nil {
		t.Fatal("session exchange failed")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	if err := app.Shutdown(ctx); err != nil {
		t.Fatal("application shutdown failed")
	}

	if app.sessions.validateSession(token) {
		t.Error("session remained valid after shutdown")
	}
}

func TestApplicationServerLifecycle(t *testing.T) {
	listener, err := NewListener()
	if err != nil {
		t.Fatal("listener initialization failed")
	}
	defer listener.Close()

	app, err := NewApplicationServer(
		listener.Addr().String(),
	)
	if err != nil {
		t.Fatal("application initialization failed")
	}

	token, err := app.sessions.exchangeLaunchToken(
		app.sessions.launchToken,
	)
	if err != nil {
		t.Fatal("session exchange failed")
	}

	serverErrors := make(chan error, 1)

	go func() {
		serverErrors <- app.Serve(listener)
	}()

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		app.Shutdown(ctx)
	})

	transport := &http.Transport{
		Proxy: nil,
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{
		Transport: transport,
		Timeout:   5 * time.Second,
	}

	request, err := http.NewRequest(
		http.MethodGet,
		"http://"+listener.Addr().String()+"/api/session/status",
		nil,
	)
	if err != nil {
		t.Fatal("request creation failed")
	}

	request.Header.Set(
		"Authorization",
		"Bearer "+token,
	)

	response, err := client.Do(request)
	if err != nil {
		t.Fatal("application HTTP request failed")
	}

	response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Errorf(
			"status = %d; expected 200",
			response.StatusCode,
		)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	if err := app.Shutdown(ctx); err != nil {
		t.Fatal("application shutdown failed")
	}

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			t.Error("unexpected server termination")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("application server did not terminate")
	}

	if app.sessions.validateSession(token) {
		t.Error("credential remained valid after server termination")
	}

	response, err = client.Do(request)
	if err == nil {
		response.Body.Close()
		t.Error("server accepted a request after shutdown")
	}
}

func TestApplicationServeFailureRevokesSession(t *testing.T) {
	listener, err := NewListener()
	if err != nil {
		t.Fatal("listener initialization failed")
	}

	app, err := NewApplicationServer(
		listener.Addr().String(),
	)
	if err != nil {
		listener.Close()
		t.Fatal("application initialization failed")
	}

	token, err := app.sessions.exchangeLaunchToken(
		app.sessions.launchToken,
	)
	if err != nil {
		listener.Close()
		t.Fatal("session exchange failed")
	}

	listener.Close()

	if err := app.Serve(listener); err == nil {
		t.Error("closed listener did not produce a server error")
	}

	if app.sessions.validateSession(token) {
		t.Error("session remained valid after server failure")
	}
}
