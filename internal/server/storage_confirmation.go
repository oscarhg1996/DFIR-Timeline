package server

import (
	"errors"

	"github.com/oscarhg1996/DFIR-Timeline/internal/storageconfig"
)

var (
	errStorageConfirmationInvalid = errors.New(
		"invalid or expired storage confirmation",
	)

	errStorageValidationFailed = errors.New(
		"storage location validation failed",
	)

	errStoragePersistenceFailed = errors.New(
		"storage configuration persistence failed",
	)
)

// confirm consumes an approved selection and persists
// its configuration without changing the active store.
func (s *storageSelectionController) confirm(
	token string,
	identifier string,
	validate func(string) error,
	save func(storageconfig.Config) error,
) error {
	s.mu.Lock()

	if s.busy {
		s.mu.Unlock()
		return errStorageSelectionBusy
	}

	if validate == nil ||
		save == nil ||
		identifier == "" ||
		token == "" ||
		s.verifySession == nil ||
		s.status.State != "ready" ||
		!s.selectionValidLocked(token, identifier) {
		s.mu.Unlock()
		return errStorageConfirmationInvalid
	}

	directory := s.status.Directory

	s.busy = true
	s.status.State = "confirming"

	s.mu.Unlock()

	validationErr := validate(directory)

	s.mu.Lock()
	defer s.mu.Unlock()

	defer func() {
		s.busy = false
		s.clearLocked()
	}()

	if !s.selectionValidLocked(token, identifier) {
		return errStorageConfirmationInvalid
	}

	if validationErr != nil {
		return errStorageValidationFailed
	}

	config := storageconfig.Config{
		SchemaVersion: storageconfig.SchemaVersion,
		Mode:          storageconfig.ModeCustom,
		Directory:     directory,
	}

	if err := storageconfig.Validate(config); err != nil {
		return errStorageValidationFailed
	}

	if err := save(config); err != nil {
		return errStoragePersistenceFailed
	}

	return nil
}

// useDefault saves an explicit default configuration.
// Outstanding selections are invalidated.
func (s *storageSelectionController) useDefault(
	token string,
	save func(storageconfig.Config) error,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed ||
		token == "" ||
		save == nil ||
		s.verifySession == nil ||
		!s.verifySession(token) {
		return errStorageConfirmationInvalid
	}

	if s.busy {
		return errStorageSelectionBusy
	}

	s.clearLocked()

	if err := save(storageconfig.Default()); err != nil {
		return errStoragePersistenceFailed
	}

	return nil
}
