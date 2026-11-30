package main

import (
	"context"
	"errors"
	"testing"
)

func TestLifecycleNormalShutdown(t *testing.T) {
	cycles := 0

	err := runLifecycle(
		context.Background(),
		func(context.Context) error {
			cycles++
			return nil
		},
	)

	if err != nil || cycles != 1 {
		t.Fatal("unexpected normal shutdown behavior")
	}
}

func TestLifecycleExplicitRestart(t *testing.T) {
	cycles := 0

	err := runLifecycle(
		context.Background(),
		func(context.Context) error {
			cycles++

			if cycles == 1 {
				return errRestartRequested
			}

			return nil
		},
	)

	if err != nil || cycles != 2 {
		t.Fatal("explicit restart was not completed")
	}
}

func TestLifecycleFailurePreventsRestart(t *testing.T) {
	expected := errors.New("shutdown failed")
	cycles := 0

	err := runLifecycle(
		context.Background(),
		func(context.Context) error {
			cycles++
			return expected
		},
	)

	if !errors.Is(err, expected) || cycles != 1 {
		t.Fatal("failed lifecycle incorrectly restarted")
	}
}

func TestLifecycleCleanupFailurePreventsRestart(t *testing.T) {
	cleanupError := errors.New("storage cleanup failed")
	cycles := 0

	err := runLifecycle(
		context.Background(),
		func(context.Context) error {
			cycles++

			return errors.Join(
				errRestartRequested,
				cleanupError,
			)
		},
	)

	if !errors.Is(err, cleanupError) || cycles != 1 {
		t.Fatal("restart proceeded after cleanup failure")
	}
}

func TestLifecycleCancellationPreventsRestart(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	defer cancel()

	cycles := 0

	err := runLifecycle(
		ctx,
		func(context.Context) error {
			cycles++
			cancel()
			return errRestartRequested
		},
	)

	if err != nil || cycles != 1 {
		t.Fatal("cancelled application restarted")
	}
}

func TestLifecycleAlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)

	cancel()

	err := runLifecycle(
		ctx,
		func(context.Context) error {
			t.Fatal("cancelled lifecycle started")
			return nil
		},
	)

	if err != nil {
		t.Fatal(err)
	}
}

func TestLifecycleRejectsMissingCycle(t *testing.T) {
	err := runLifecycle(
		context.Background(),
		nil,
	)

	if err == nil {
		t.Fatal("missing lifecycle accepted")
	}
}
