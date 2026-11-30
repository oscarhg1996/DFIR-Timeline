package server

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/folderpicker"
)

const selectionTestOwner = "synthetic-session-owner"

func waitForStorageSelection(
	t *testing.T,
	controller *storageSelectionController,
) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)

	for time.Now().Before(deadline) {
		controller.mu.Lock()
		busy := controller.busy
		controller.mu.Unlock()

		if !busy {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatal("selection worker did not finish")
}

func TestStorageSelectionSuccess(t *testing.T) {
	directory := t.TempDir()

	controller := newStorageSelectionController(
		func() (string, error) {
			return directory, nil
		},
		func(selected string) error {
			if selected != directory {
				return errors.New("incorrect directory")
			}

			return nil
		},
		func(token string) bool {
			return token == selectionTestOwner
		},
	)

	id, err := controller.start(selectionTestOwner)

	if err != nil || id == "" {
		t.Fatalf("unable to start selection: %v", err)
	}

	waitForStorageSelection(t, controller)

	status := controller.selectionStatus(
		selectionTestOwner,
	)

	if status.State != "ready" ||
		status.ID != id ||
		status.Directory != directory {
		t.Fatalf("unexpected selection status: %+v", status)
	}
}

func TestStorageSelectionRejectsConcurrentDialog(t *testing.T) {
	release := make(chan struct{})
	defer close(release)

	controller := newStorageSelectionController(
		func() (string, error) {
			<-release
			return "", folderpicker.ErrCancelled
		},
		func(string) error {
			return nil
		},
		func(string) bool {
			return true
		},
	)

	if _, err := controller.start(selectionTestOwner); err != nil {
		t.Fatal(err)
	}

	if _, err := controller.start(selectionTestOwner); !errors.Is(
		err, errStorageSelectionBusy,
	) {
		t.Fatal("concurrent dialog accepted")
	}

	if _, err := controller.start("another-session"); !errors.Is(
		err, errStorageSelectionBusy,
	) {
		t.Fatal("concurrent dialog from another session accepted")
	}
}

func TestStorageSelectionOwnerIsolation(t *testing.T) {
	directory := t.TempDir()

	controller := newStorageSelectionController(
		func() (string, error) {
			return directory, nil
		},
		func(string) error {
			return nil
		},
		func(string) bool {
			return true
		},
	)

	if _, err := controller.start(selectionTestOwner); err != nil {
		t.Fatal(err)
	}

	waitForStorageSelection(t, controller)

	status := controller.selectionStatus("different-owner")

	if status.State != "idle" ||
		status.ID != "" ||
		status.Directory != "" {
		t.Fatal("selection leaked to another session")
	}
}

func TestStorageSelectionTerminalStates(t *testing.T) {
	cases := []struct {
		name         string
		pickError    error
		inspectError error
		expected     string
	}{
		{
			"cancelled",
			folderpicker.ErrCancelled,
			nil,
			"cancelled",
		},
		{
			"picker failed",
			errors.New("picker failed"),
			nil,
			"failed",
		},
		{
			"unsafe directory",
			nil,
			errors.New("unsafe location"),
			"rejected",
		},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			directory := t.TempDir()

			controller := newStorageSelectionController(
				func() (string, error) {
					return directory, item.pickError
				},
				func(string) error {
					return item.inspectError
				},
				func(string) bool {
					return true
				},
			)

			if _, err := controller.start(
				selectionTestOwner,
			); err != nil {
				t.Fatal(err)
			}

			waitForStorageSelection(t, controller)

			status := controller.selectionStatus(
				selectionTestOwner,
			)

			if status.State != item.expected ||
				status.Directory != "" {
				t.Fatalf("unexpected status: %+v", status)
			}
		})
	}
}

func TestStorageSelectionConfirmationExpires(t *testing.T) {
	directory := t.TempDir()
	initial := time.Now()

	var elapsed atomic.Int64

	controller := newStorageSelectionController(
		func() (string, error) {
			return directory, nil
		},
		func(string) error {
			return nil
		},
		func(string) bool {
			return true
		},
	)

	controller.now = func() time.Time {
		return initial.Add(time.Duration(elapsed.Load()))
	}

	if _, err := controller.start(selectionTestOwner); err != nil {
		t.Fatal(err)
	}

	waitForStorageSelection(t, controller)

	elapsed.Store(int64(4 * time.Minute))

	if controller.selectionStatus(
		selectionTestOwner,
	).State != "ready" {
		t.Fatal("selection expired prematurely")
	}

	elapsed.Store(int64(5 * time.Minute))

	status := controller.selectionStatus(
		selectionTestOwner,
	)

	if status.State != "expired" ||
		status.Directory != "" {
		t.Fatal("selection did not expire")
	}
}

func TestStorageSelectionExpiredSession(t *testing.T) {
	release := make(chan struct{})
	directory := t.TempDir()

	var authorized atomic.Bool
	authorized.Store(true)

	controller := newStorageSelectionController(
		func() (string, error) {
			<-release
			return directory, nil
		},
		func(string) error {
			return nil
		},
		func(string) bool {
			return authorized.Load()
		},
	)

	_, err := controller.start(selectionTestOwner)

	authorized.Store(false)
	close(release)

	if err != nil {
		t.Fatal(err)
	}

	waitForStorageSelection(t, controller)

	authorized.Store(true)

	status := controller.selectionStatus(
		selectionTestOwner,
	)

	if status.State != "idle" ||
		status.Directory != "" {
		t.Fatal("expired session retained selection")
	}
}

func TestStorageSelectionUnauthorizedStart(t *testing.T) {
	controller := newStorageSelectionController(
		func() (string, error) {
			return "", errors.New("unexpected picker")
		},
		func(string) error {
			return nil
		},
		func(string) bool {
			return false
		},
	)

	if _, err := controller.start(selectionTestOwner); !errors.Is(
		err, errStorageSelectionUnavailable,
	) {
		t.Fatal("unauthorized selection accepted")
	}
}

func TestStorageSelectionShutdown(t *testing.T) {
	release := make(chan struct{})
	directory := t.TempDir()

	controller := newStorageSelectionController(
		func() (string, error) {
			<-release
			return directory, nil
		},
		func(string) error {
			return nil
		},
		func(string) bool {
			return true
		},
	)

	_, err := controller.start(selectionTestOwner)

	controller.shutdown()
	close(release)

	if err != nil {
		t.Fatal(err)
	}

	waitForStorageSelection(t, controller)

	status := controller.selectionStatus(
		selectionTestOwner,
	)

	if status.State != "idle" ||
		status.Directory != "" {
		t.Fatal("shutdown retained selection")
	}

	if _, err := controller.start(selectionTestOwner); !errors.Is(
		err, errStorageSelectionUnavailable,
	) {
		t.Fatal("selection accepted after shutdown")
	}
}

func TestStorageSelectionExpiredDialogRemainsExclusive(t *testing.T) {
	release := make(chan struct{})
	defer close(release)

	initial := time.Now()

	var elapsed atomic.Int64

	controller := newStorageSelectionController(
		func() (string, error) {
			<-release
			return "", folderpicker.ErrCancelled
		},
		func(string) error {
			return nil
		},
		func(string) bool {
			return true
		},
	)

	controller.now = func() time.Time {
		return initial.Add(time.Duration(elapsed.Load()))
	}

	if _, err := controller.start(selectionTestOwner); err != nil {
		t.Fatal(err)
	}

	elapsed.Store(int64(storageDialogLifetime))

	if controller.selectionStatus(
		selectionTestOwner,
	).State != "expired" {
		t.Fatal("dialog did not expire")
	}

	if _, err := controller.start(selectionTestOwner); !errors.Is(
		err, errStorageSelectionBusy,
	) {
		t.Fatal("expired dialog permitted overlapping selection")
	}
}
