package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func validIntegrationCredential(token string) bool {
	if len(token) != 43 {
		return false
	}

	decoded, err := base64.RawURLEncoding.Strict().
		DecodeString(token)

	return err == nil &&
		len(decoded) == 32 &&
		base64.RawURLEncoding.EncodeToString(decoded) == token
}

func TestApplicationAuthenticationEndToEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	launched := make(chan string, 1)
	result := make(chan error, 1)
	done := make(chan struct{})

	mockLauncher := func(target string) error {
		launched <- target
		return nil
	}

	go func() {
		defer close(done)
		result <- runApplication(ctx, mockLauncher)
	}()

	t.Cleanup(func() {
		cancel()

		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("application cleanup timed out")
		}
	})

	var target string

	select {
	case target = <-launched:
	case <-result:
		t.Fatal("application terminated before authentication")
	case <-time.After(10 * time.Second):
		t.Fatal("application startup timed out")
	}

	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatal("invalid launch URL")
	}

	port, err := strconv.Atoi(parsed.Port())

	if err != nil ||
		port < 1 ||
		port > 65535 ||
		parsed.Scheme != "http" ||
		parsed.Hostname() != "127.0.0.1" ||
		parsed.Host != net.JoinHostPort(
			"127.0.0.1", strconv.Itoa(port),
		) ||
		parsed.User != nil ||
		parsed.Path != "/" ||
		parsed.RawPath != "" ||
		parsed.RawQuery != "" ||
		parsed.ForceQuery {
		t.Fatal("unexpected launch destination")
	}

	launchToken, found := strings.CutPrefix(
		parsed.Fragment,
		"launch_token=",
	)

	if !found || !validIntegrationCredential(launchToken) {
		t.Fatal("invalid launch credential")
	}

	origin := "http://" + parsed.Host

	transport := &http.Transport{
		Proxy: nil,
	}

	defer transport.CloseIdleConnections()

	client := &http.Client{
		Transport: transport,
		Timeout:   5 * time.Second,
		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			return http.ErrUseLastResponse
		},
	}

	request := func(
		method string,
		path string,
		body []byte,
		token string,
		requestOrigin string,
		expectedStatus int,
	) []byte {
		t.Helper()

		req, err := http.NewRequest(
			method,
			origin+path,
			bytes.NewReader(body),
		)
		if err != nil {
			t.Fatal("request creation failed")
		}

		if method == http.MethodPost {
			req.Header.Set(
				"Content-Type",
				"application/json",
			)
		}

		if requestOrigin != "" {
			req.Header.Set("Origin", requestOrigin)
		}

		if token != "" {
			req.Header.Set(
				"Authorization",
				"Bearer "+token,
			)
		}

		response, err := client.Do(req)
		if err != nil {
			t.Fatal("authentication HTTP request failed")
		}
		defer response.Body.Close()

		if response.StatusCode != expectedStatus {
			t.Fatalf(
				"%s %s returned %d; expected %d",
				method,
				path,
				response.StatusCode,
				expectedStatus,
			)
		}

		if response.Header.Get("Cache-Control") != "no-store" {
			t.Error("response missing cache protection")
		}

		data, err := io.ReadAll(
			io.LimitReader(response.Body, 65537),
		)
		if err != nil {
			t.Fatal("response read failed")
		}

		if len(data) > 65536 {
			t.Fatal("unexpected response size")
		}

		return data
	}

	t.Log("Verifying application availability")

	request(
		http.MethodGet,
		"/health",
		nil,
		"",
		"",
		http.StatusOK,
	)

	t.Log("Verifying unauthorized access rejection")

	request(
		http.MethodGet,
		"/api/session/status",
		nil,
		"",
		"",
		http.StatusUnauthorized,
	)

	exchangeBody, err := json.Marshal(
		map[string]string{
			"launch_token": launchToken,
		},
	)
	if err != nil {
		t.Fatal("exchange request encoding failed")
	}

	t.Log("Verifying missing Origin rejection")

	request(
		http.MethodPost,
		"/api/session/exchange",
		exchangeBody,
		"",
		"",
		http.StatusForbidden,
	)

	t.Log("Verifying cross-origin rejection")

	request(
		http.MethodPost,
		"/api/session/exchange",
		exchangeBody,
		"",
		"http://untrusted.invalid",
		http.StatusForbidden,
	)

	t.Log("Exchanging legitimate launch credential")

	exchangeResponse := request(
		http.MethodPost,
		"/api/session/exchange",
		exchangeBody,
		"",
		origin,
		http.StatusOK,
	)

	var exchange struct {
		SessionToken string `json:"session_token"`
	}

	if err := json.Unmarshal(
		exchangeResponse,
		&exchange,
	); err != nil {
		t.Fatal("invalid session exchange response")
	}

	sessionToken := exchange.SessionToken

	if !validIntegrationCredential(sessionToken) {
		t.Fatal("invalid session credential")
	}

	if sessionToken == launchToken {
		t.Fatal("launch and session credentials are identical")
	}

	t.Log("Verifying launch credential replay rejection")

	request(
		http.MethodPost,
		"/api/session/exchange",
		exchangeBody,
		"",
		origin,
		http.StatusUnauthorized,
	)

	t.Log("Verifying launch credential cannot authorize API access")

	request(
		http.MethodGet,
		"/api/session/status",
		nil,
		launchToken,
		"",
		http.StatusUnauthorized,
	)

	t.Log("Verifying invalid session credential rejection")

	invalidToken := strings.Repeat("A", 43)

	if invalidToken == sessionToken {
		invalidToken = strings.Repeat("B", 42) + "A"
	}

	request(
		http.MethodGet,
		"/api/session/status",
		nil,
		invalidToken,
		"",
		http.StatusUnauthorized,
	)

	t.Log("Verifying established session")

	statusResponse := request(
		http.MethodGet,
		"/api/session/status",
		nil,
		sessionToken,
		"",
		http.StatusOK,
	)

	var status struct {
		Authenticated bool `json:"authenticated"`
	}

	if err := json.Unmarshal(
		statusResponse,
		&status,
	); err != nil || !status.Authenticated {
		t.Fatal("session verification failed")
	}

	t.Log("Verifying session is not inherited by other requests")

	request(
		http.MethodGet,
		"/api/session/status",
		nil,
		"",
		"",
		http.StatusUnauthorized,
	)

	t.Log("Verifying graceful application shutdown")

	cancel()

	select {
	case err := <-result:
		if err != nil {
			t.Fatal("application shutdown failed")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("application shutdown timed out")
	}

	transport.CloseIdleConnections()

	connection, err := net.DialTimeout(
		"tcp4",
		parsed.Host,
		time.Second,
	)

	if err == nil {
		connection.Close()
		t.Fatal("listener remained accessible after shutdown")
	}

	t.Log("End-to-end authentication workflow passed")
}
