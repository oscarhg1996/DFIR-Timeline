package server

import (
	"crypto/sha256"
	"errors"
	"sync"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/folderpicker"
)

const (
	storageDialogLifetime       = 10 * time.Minute
	storageConfirmationLifetime = 5 * time.Minute
)

var (
	errStorageSelectionBusy = errors.New(
		"storage selection already in progress",
	)

	errStorageSelectionUnavailable = errors.New(
		"storage selection unavailable",
	)
)

type storageSelectionStatus struct {
	ID        string `json:"selection_id,omitempty"`
	State     string `json:"state"`
	Directory string `json:"directory,omitempty"`
}

type storageSelectionController struct {
	mu sync.Mutex

	closed bool
	busy   bool

	owner     [32]byte
	status    storageSelectionStatus
	expiresAt time.Time

	pick          func() (string, error)
	inspect       func(string) error
	verifySession func(string) bool
	now           func() time.Time
}

func newStorageSelectionController(
	pick func() (string, error),
	inspect func(string) error,
	verifySession func(string) bool,
) *storageSelectionController {
	return &storageSelectionController{
		pick:          pick,
		inspect:       inspect,
		verifySession: verifySession,
		now:           time.Now,
		status: storageSelectionStatus{
			State: "idle",
		},
	}
}

// start launches the native dialog independently of the
// HTTP request lifecycle.
func (s *storageSelectionController) start(
	token string,
) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed ||
		s.pick == nil ||
		s.inspect == nil ||
		s.verifySession == nil ||
		token == "" ||
		!s.verifySession(token) {
		return "", errStorageSelectionUnavailable
	}

	if s.busy {
		return "", errStorageSelectionBusy
	}

	identifier, err := generateToken()

	if err != nil {
		return "", err
	}

	s.owner = sha256.Sum256([]byte(token))
	s.busy = true

	s.status = storageSelectionStatus{
		ID:    identifier,
		State: "selecting",
	}

	s.expiresAt = s.now().Add(
		storageDialogLifetime,
	)

	go s.runSelection(token, identifier)

	return identifier, nil
}

func (s *storageSelectionController) selectionValidLocked(
	token string,
	identifier string,
) bool {
	return !s.closed &&
		s.status.ID == identifier &&
		s.owner == sha256.Sum256([]byte(token)) &&
		s.now().Before(s.expiresAt) &&
		s.verifySession(token)
}

func (s *storageSelectionController) runSelection(
	token string,
	identifier string,
) {
	defer func() {
		s.mu.Lock()
		s.busy = false
		s.mu.Unlock()
	}()

	directory, err := s.pick()

	s.mu.Lock()

	if !s.selectionValidLocked(token, identifier) {
		s.clearLocked()
		s.mu.Unlock()
		return
	}

	if errors.Is(err, folderpicker.ErrCancelled) {
		s.status.State = "cancelled"
		s.mu.Unlock()
		return
	}

	if err != nil || directory == "" {
		s.status.State = "failed"
		s.mu.Unlock()
		return
	}

	s.status.State = "validating"
	s.mu.Unlock()

	// Inspection must not write to the selected directory.
	err = s.inspect(directory)

	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.selectionValidLocked(token, identifier) {
		s.clearLocked()
		return
	}

	if err != nil {
		s.status.State = "rejected"
		return
	}

	s.status.State = "ready"
	s.status.Directory = directory

	s.expiresAt = s.now().Add(
		storageConfirmationLifetime,
	)
}

// selectionStatus exposes a selection only to its owner.
// Status polling does not extend the confirmation deadline.
func (s *storageSelectionController) selectionStatus(
	token string,
) storageSelectionStatus {
	s.mu.Lock()
	defer s.mu.Unlock()

	idle := storageSelectionStatus{
		State: "idle",
	}

	if s.closed || token == "" ||
		s.verifySession == nil ||
		!s.verifySession(token) {
		return idle
	}

	if s.owner != sha256.Sum256([]byte(token)) {
		return idle
	}

	if !s.now().Before(s.expiresAt) {
		s.clearLocked()

		return storageSelectionStatus{
			State: "expired",
		}
	}

	return s.status
}

func (s *storageSelectionController) clearLocked() {
	s.owner = [32]byte{}
	s.expiresAt = time.Time{}

	s.status = storageSelectionStatus{
		State: "idle",
	}
}

// shutdown discards pending selections. A dialog that
// remains open cannot publish its result after shutdown.
func (s *storageSelectionController) shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = true
	s.clearLocked()
}
