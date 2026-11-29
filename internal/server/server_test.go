package server

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListenerIsLoopback(t *testing.T) {
	listener, err := NewListener()
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("expected TCP listener")
	}

	if address.IP.String() != "127.0.0.1" {
		t.Fatalf("unexpected listener address: %s", address.IP)
	}

	if address.Port == 0 {
		t.Fatal("expected assigned port")
	}
}

func TestHealthEndpoint(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodGet,
		"/health",
		nil,
	)

	response := httptest.NewRecorder()
	request.Host = "127.0.0.1:12345"
	newTestHTTPServer(t, "127.0.0.1:12345").Handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Errorf("unexpected status: %d", response.Code)
	}

	if response.Body.String() != `{"status":"ok"}` {
		t.Errorf("unexpected response: %s", response.Body.String())
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Error("missing no-store cache control")
	}

	if response.Header().Get("Content-Type") != "application/json" {
		t.Error("unexpected content type")
	}

	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing nosniff header")
	}
}

func TestHealthRejectsPost(t *testing.T) {
	request := httptest.NewRequest(
		http.MethodPost,
		"/health",
		nil,
	)

	response := httptest.NewRecorder()

	request.Host = "127.0.0.1:12345"
	newTestHTTPServer(t, "127.0.0.1:12345").Handler.ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Errorf("unexpected status: %d", response.Code)
	}
}
