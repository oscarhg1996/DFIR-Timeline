package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestApplicationBanner(t *testing.T) {
	expected := "DFIR-Timeline v0.5.0-dev"
	actual := applicationBanner()

	if actual != expected {
		t.Errorf(
			"applicationBanner() = %q; expected %q",
			actual,
			expected,
		)
	}
}

func TestRunApplicationCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	result := make(chan error, 1)
	launched := make(chan string, 1)

	mockLauncher := func(target string) error {
		launched <- target
		return nil
	}

	go func() {
		result <- runApplication(ctx, mockLauncher)
	}()

	select {
	case <-launched:
	// Application reached the browser launch stage.

	case err := <-result:
		t.Fatalf(
			"application terminated prematurely: %v",
			err,
		)

	case <-time.After(10 * time.Second):
		t.Fatal("application startup timed out")
	}

	cancel()

	select {
	case err := <-result:
		if err != nil {
			t.Errorf("application shutdown failed: %v", err)
		}

	case <-time.After(10 * time.Second):
		t.Fatal("application did not terminate after cancellation")
	}
}

func TestRunApplicationCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	called := false

	mockLauncher := func(target string) error {
		called = true
		return nil
	}

	if err := runApplication(ctx, mockLauncher); err != nil {
		t.Errorf("cancelled application returned an error: %v", err)
	}

	if called {
		t.Error("cancelled application attempted browser launch")
	}
}

func TestRunApplicationNilLauncher(t *testing.T) {
	err := runApplication(
		context.Background(),
		nil,
	)

	if err == nil {
		t.Error("application accepted a nil browser launcher")
	}
}

func TestApplicationBrowserLaunch(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	launched := make(chan string, 1)
	result := make(chan error, 1)

	mockLauncher := func(target string) error {
		launched <- target
		return nil
	}

	go func() {
		result <- runApplication(ctx, mockLauncher)
	}()

	var target string

	select {
	case target = <-launched:

	case err := <-result:
		t.Fatalf("application startup failed: %v", err)

	case <-time.After(10 * time.Second):
		t.Fatal("browser launch was not requested")
	}

	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatal("invalid application launch URL")
	}

	if parsed.Scheme != "http" ||
		parsed.Hostname() != "127.0.0.1" ||
		parsed.Port() == "" ||
		parsed.Path != "/" ||
		parsed.RawQuery != "" ||
		!strings.HasPrefix(parsed.Fragment, "launch_token=") {
		t.Fatal("unexpected application launch URL")
	}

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

	baseURL, _, _ := strings.Cut(target, "#")
	response, err := client.Get(baseURL + "health")
	if err != nil {
		t.Fatal("application health request failed")
	}

	body, err := io.ReadAll(response.Body)
	response.Body.Close()

	if err != nil {
		t.Fatal("application health response read failed")
	}

	if response.StatusCode != http.StatusOK {
		t.Error("application health endpoint unavailable")
	}

	if string(body) != `{"status":"ok"}` {
		t.Error("unexpected application health response")
	}

	cancel()

	select {
	case err := <-result:
		if err != nil {
			t.Errorf("application shutdown failed: %v", err)
		}

	case <-time.After(10 * time.Second):
		t.Fatal("application shutdown timed out")
	}

	select {
	case <-launched:
		t.Error("browser launch requested more than once")
	default:
	}
}

func TestApplicationBrowserLaunchFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	result := make(chan error, 1)
	launched := make(chan string, 1)

	mockLauncher := func(target string) error {
		launched <- target
		return errors.New("simulated browser launch failure")
	}

	go func() {
		result <- runApplication(ctx, mockLauncher)
	}()

	var target string

	select {
	case target = <-launched:

	case err := <-result:
		t.Fatalf(
			"application terminated after launch failure: %v",
			err,
		)

	case <-time.After(10 * time.Second):
		t.Fatal("browser launch was not attempted")
	}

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

	baseURL, _, _ := strings.Cut(target, "#")
	response, err := client.Get(baseURL + "health")
	if err != nil {
		t.Fatal("server unavailable after browser launch failure")
	}
	response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Error("server health check failed after browser launch failure")
	}

	cancel()

	select {
	case err := <-result:
		if err != nil {
			t.Errorf("application shutdown failed: %v", err)
		}

	case <-time.After(10 * time.Second):
		t.Fatal("application shutdown timed out")
	}
}
