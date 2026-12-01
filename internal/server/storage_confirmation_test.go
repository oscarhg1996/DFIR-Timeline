package server

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/storageconfig"
)

func readyStorageConfirmation(
	t *testing.T,
) (*storageSelectionController, string, string) {
	t.Helper()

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

	identifier, err := controller.start(selectionTestOwner)

	if err != nil {
		t.Fatal(err)
	}

	waitForStorageSelection(t, controller)

	return controller, identifier, directory
}

func TestStorageConfirmationPersistsSelection(t *testing.T) {
	controller, id, directory := readyStorageConfirmation(t)

	store, err := storageconfig.NewStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	validated := false

	err = controller.confirm(
		selectionTestOwner,
		id,
		func(selected string) error {
			validated = selected == directory

			if !validated {
				return errors.New("incorrect directory")
			}

			return nil
		},
		store.Save,
	)

	if err != nil || !validated {
		t.Fatalf("confirmation failed: %v", err)
	}

	config, err := store.Load()

	if err != nil ||
		config.Mode != storageconfig.ModeCustom ||
		config.Directory != directory {
		t.Fatal("incorrect configuration persisted")
	}

	if controller.selectionStatus(
		selectionTestOwner,
	).State != "idle" {
		t.Fatal("confirmed selection was retained")
	}
}

func TestStorageConfirmationRejectsWrongOwner(t *testing.T) {
	controller, id, _ := readyStorageConfirmation(t)

	err := controller.confirm(
		"another-session",
		id,
		func(string) error {
			t.Fatal("unauthorized validation")
			return nil
		},
		func(storageconfig.Config) error {
			t.Fatal("unauthorized persistence")
			return nil
		},
	)

	if !errors.Is(err, errStorageConfirmationInvalid) {
		t.Fatal("incorrect owner accepted")
	}
}

func TestStorageConfirmationRejectsWrongID(t *testing.T) {
	controller, _, _ := readyStorageConfirmation(t)

	err := controller.confirm(
		selectionTestOwner,
		"incorrect-selection",
		func(string) error {
			t.Fatal("unexpected validation")
			return nil
		},
		func(storageconfig.Config) error {
			t.Fatal("unexpected persistence")
			return nil
		},
	)

	if !errors.Is(err, errStorageConfirmationInvalid) {
		t.Fatal("incorrect selection accepted")
	}
}

func TestStorageConfirmationRejectsReplay(t *testing.T) {
	controller, id, _ := readyStorageConfirmation(t)

	saves := 0

	validate := func(string) error {
		return nil
	}

	save := func(storageconfig.Config) error {
		saves++
		return nil
	}

	if err := controller.confirm(
		selectionTestOwner, id, validate, save,
	); err != nil {
		t.Fatal(err)
	}

	err := controller.confirm(
		selectionTestOwner, id, validate, save,
	)

	if !errors.Is(err, errStorageConfirmationInvalid) ||
		saves != 1 {
		t.Fatal("confirmation replay accepted")
	}
}

func TestStorageConfirmationRejectsExpiredSelection(t *testing.T) {
	controller, id, _ := readyStorageConfirmation(t)

	controller.mu.Lock()
	controller.expiresAt = time.Now().Add(-time.Second)
	controller.mu.Unlock()

	err := controller.confirm(
		selectionTestOwner,
		id,
		func(string) error {
			t.Fatal("expired selection validated")
			return nil
		},
		func(storageconfig.Config) error {
			t.Fatal("expired selection persisted")
			return nil
		},
	)

	if !errors.Is(err, errStorageConfirmationInvalid) {
		t.Fatal("expired selection accepted")
	}
}

func TestStorageConfirmationRevalidatesDirectory(t *testing.T) {
	controller, id, _ := readyStorageConfirmation(t)

	err := controller.confirm(
		selectionTestOwner,
		id,
		func(string) error {
			return errors.New("directory no longer safe")
		},
		func(storageconfig.Config) error {
			t.Fatal("invalid location persisted")
			return nil
		},
	)

	if !errors.Is(err, errStorageValidationFailed) {
		t.Fatal("failed validation was ignored")
	}

	if controller.selectionStatus(
		selectionTestOwner,
	).State != "idle" {
		t.Fatal("failed selection retained")
	}
}

func TestStorageConfirmationHandlesSaveFailure(t *testing.T) {
	controller, id, _ := readyStorageConfirmation(t)

	err := controller.confirm(
		selectionTestOwner,
		id,
		func(string) error {
			return nil
		},
		func(storageconfig.Config) error {
			return errors.New("simulated write failure")
		},
	)

	if !errors.Is(err, errStoragePersistenceFailed) {
		t.Fatal("save failure was ignored")
	}

	if controller.selectionStatus(
		selectionTestOwner,
	).State != "idle" {
		t.Fatal("failed confirmation retained")
	}
}

func TestStorageConfirmationRechecksSession(t *testing.T) {
	controller, id, _ := readyStorageConfirmation(t)

	var authorized atomic.Bool
	authorized.Store(true)

	controller.mu.Lock()
	controller.verifySession = func(string) bool {
		return authorized.Load()
	}
	controller.mu.Unlock()

	err := controller.confirm(
		selectionTestOwner,
		id,
		func(string) error {
			authorized.Store(false)
			return nil
		},
		func(storageconfig.Config) error {
			t.Fatal("revoked session persisted configuration")
			return nil
		},
	)

	if !errors.Is(err, errStorageConfirmationInvalid) {
		t.Fatal("revoked session accepted")
	}
}

func TestStorageConfirmationRejectsConcurrentOperations(t *testing.T) {
	controller, id, _ := readyStorageConfirmation(t)

	entered := make(chan struct{})
	release := make(chan struct{})
	completed := make(chan error, 1)

	defer func() {
		close(release)
		select {
		case <-completed:
		case <-time.After(5 * time.Second):
			t.Error("confirmation worker did not finish")
		}
	}()

	var saves atomic.Int32

	save := func(storageconfig.Config) error {
		saves.Add(1)
		return nil
	}

	go func() {
		completed <- controller.confirm(
			selectionTestOwner,
			id,
			func(string) error {
				close(entered)
				<-release
				return nil
			},
			save,
		)
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("confirmation did not start")
	}

	if _, err := controller.start(
		selectionTestOwner,
	); !errors.Is(err, errStorageSelectionBusy) {
		t.Fatal("new dialog accepted during confirmation")
	}

	if err := controller.confirm(
		selectionTestOwner,
		id,
		func(string) error { return nil },
		save,
	); !errors.Is(err, errStorageSelectionBusy) {
		t.Fatal("concurrent confirmation accepted")
	}

	if err := controller.useDefault(
		selectionTestOwner,
		save,
	); !errors.Is(err, errStorageSelectionBusy) {
		t.Fatal("default reset accepted during confirmation")
	}

	if saves.Load() != 0 {
		t.Fatal("configuration persisted prematurely")
	}
}

func TestStorageConfirmationShutdownPreventsSave(t *testing.T) {
	controller, id, _ := readyStorageConfirmation(t)

	err := controller.confirm(
		selectionTestOwner,
		id,
		func(string) error {
			controller.shutdown()
			return nil
		},
		func(storageconfig.Config) error {
			t.Fatal("configuration saved after shutdown")
			return nil
		},
	)

	if !errors.Is(err, errStorageConfirmationInvalid) {
		t.Fatal("shutdown confirmation accepted")
	}
}

func TestStorageConfirmationUseDefault(t *testing.T) {
	controller, id, _ := readyStorageConfirmation(t)

	store, err := storageconfig.NewStore(t.TempDir())

	if err != nil {
		t.Fatal(err)
	}

	if err := controller.useDefault(
		selectionTestOwner,
		store.Save,
	); err != nil {
		t.Fatal(err)
	}

	config, err := store.Load()

	if err != nil || config != storageconfig.Default() {
		t.Fatal("default configuration not persisted")
	}

	err = controller.confirm(
		selectionTestOwner,
		id,
		func(string) error {
			t.Fatal("outdated selection validated")
			return nil
		},
		store.Save,
	)

	if !errors.Is(err, errStorageConfirmationInvalid) {
		t.Fatal("default reset retained outdated selection")
	}
}

func TestStorageConfirmationRejectsUnauthorizedDefault(t *testing.T) {
	controller, _, _ := readyStorageConfirmation(t)

	controller.mu.Lock()
	controller.verifySession = func(string) bool {
		return false
	}
	controller.mu.Unlock()

	err := controller.useDefault(
		selectionTestOwner,
		func(storageconfig.Config) error {
			t.Fatal("unauthorized default persisted")
			return nil
		},
	)

	if !errors.Is(err, errStorageConfirmationInvalid) {
		t.Fatal("unauthorized default reset accepted")
	}
}
