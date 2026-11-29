package main

import (
	"context"
	"testing"
	"time"
)

func TestApplicationBanner(t *testing.T) {
	expected := "DFIR-Timeline v0.1.0-dev"
	actual := applicationBanner()

	if actual != expected {
		t.Errorf(
			"applicationBanner() = %q; expected %q",
			actual,
			expected,
		)
	}
}

// TestRunApplicationCancellation verifies that the
// application terminates successfully when cancelled.
func TestRunApplicationCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	result := make(chan error, 1)

	go func() {
		result <- runApplication(ctx)
	}()

	select {
	case err := <-result:
		t.Fatalf(
			"application terminated before cancellation: %v",
			err,
		)

	case <-time.After(100 * time.Millisecond):
		// Application has not terminated prematurely.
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

// TestRunApplicationCancelledContext verifies that an
// already-cancelled context does not leave the server running.
func TestRunApplicationCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	result := make(chan error, 1)

	go func() {
		result <- runApplication(ctx)
	}()

	select {
	case err := <-result:
		if err != nil {
			t.Errorf(
				"application failed with cancelled context: %v",
				err,
			)
		}

	case <-time.After(10 * time.Second):
		t.Fatal("application did not terminate")
	}
}
