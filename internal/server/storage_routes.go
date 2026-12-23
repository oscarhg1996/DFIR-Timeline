package server

import (
	"encoding/json"
	"errors"
	"github.com/oscarhg1996/DFIR-Timeline/internal/diagnostics"
	"github.com/oscarhg1996/DFIR-Timeline/internal/tagbank"
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"github.com/oscarhg1996/DFIR-Timeline/internal/storageconfig"
)

const maxStorageRequestSize = 4096

type storageSettings struct {
	hunts       *hunt.Store
	diagnostics *diagnostics.Logger
	tags        *tagbank.Store
	restart     *restartCoordinator
	selection   *storageSelectionController

	load     func() (storageconfig.Config, error)
	save     func(storageconfig.Config) error
	validate func(string) error

	activeConfig     *storageconfig.Config
	activeDirectory  string
	defaultDirectory string
	available        bool
}

type storageSettingsResponse struct {
	ActiveDirectory  string `json:"active_directory"`
	DefaultDirectory string `json:"default_directory"`

	Configured *storageconfig.Config `json:"configured"`

	Available          bool `json:"storage_available"`
	RestartRequired    bool `json:"restart_required"`
	ConfigurationError bool `json:"configuration_error"`
}

type storageConfirmationRequest struct {
	SelectionID string `json:"selection_id"`
	Confirm     bool   `json:"confirm"`
}

type storageDefaultRequest struct {
	Confirm bool `json:"confirm"`
}

func writeStorageJSON(
	w http.ResponseWriter,
	status int,
	value any,
) {
	w.Header().Set(
		"Content-Type",
		"application/json; charset=utf-8",
	)

	w.Header().Set("Cache-Control", "no-store")

	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeStorageError(
	w http.ResponseWriter,
	status int,
	code string,
) {
	writeStorageJSON(
		w,
		status,
		map[string]string{
			"error": code,
		},
	)
}

func (s *storageSettings) status() storageSettingsResponse {
	response := storageSettingsResponse{
		ActiveDirectory:  s.activeDirectory,
		DefaultDirectory: s.defaultDirectory,
		Available:        s.available,
	}

	config, err := s.load()

	if err != nil {
		response.ConfigurationError = true
		return response
	}

	response.Configured = &config

	response.RestartRequired =
		s.activeConfig == nil ||
			*s.activeConfig != config ||
			!s.available

	return response
}

func decodeStorageRequest(
	w http.ResponseWriter,
	r *http.Request,
	destination any,
	allowedFields ...string,
) bool {
	r.Body = http.MaxBytesReader(
		w, r.Body, maxStorageRequestSize,
	)

	return decodeIncidentRequest(
		w, r, destination, allowedFields...,
	)
}

func storageRequestError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, errStorageSelectionBusy):
		writeStorageError(
			w, http.StatusConflict,
			"storage_selection_busy",
		)

	case errors.Is(err, errStorageConfirmationInvalid):
		writeStorageError(
			w, http.StatusConflict,
			"storage_confirmation_invalid",
		)

	case errors.Is(err, errStorageValidationFailed):
		writeStorageError(
			w, http.StatusConflict,
			"storage_location_rejected",
		)

	case errors.Is(err, errStoragePersistenceFailed):
		writeStorageError(
			w, http.StatusServiceUnavailable,
			"storage_configuration_save_failed",
		)

	default:
		writeStorageError(
			w, http.StatusServiceUnavailable,
			"storage_selection_unavailable",
		)
	}
}

func registerStorageRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	profileStore *profile.Store,
	settings *storageSettings,
	expectedOrigin string,
) {
	// Every route requires an authenticated session
	// and an existing investigator profile.
	protect := func(
		mutation bool,
		handler http.HandlerFunc,
	) http.Handler {
		guarded := http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if mutation && !validateSettingsOrigin(
					w, r, expectedOrigin,
				) {
					return
				}

				if profileStore == nil ||
					settings == nil ||
					settings.selection == nil ||
					settings.load == nil ||
					settings.save == nil ||
					settings.validate == nil {
					writeStorageError(
						w, http.StatusServiceUnavailable,
						"storage_settings_unavailable",
					)
					return
				}

				if _, err := profileStore.Load(); err != nil {
					if errors.Is(
						err, profile.ErrProfileNotFound,
					) {
						writeStorageError(
							w, http.StatusConflict,
							"profile_required",
						)
					} else {
						writeStorageError(
							w, http.StatusServiceUnavailable,
							"profile_unavailable",
						)
					}

					return
				}

				handler.ServeHTTP(w, r)
			},
		)

		// Polling and configuration reads must not
		// extend the inactivity deadline.
		return requirePassiveSession(manager, guarded)
	}

	mux.Handle(
		"GET /api/storage",
		protect(false, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			writeStorageJSON(
				w, http.StatusOK, settings.status(),
			)
		}),
	)

	mux.Handle(
		"POST /api/storage/select",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var request struct{}

			if !decodeStorageRequest(
				w, r, &request,
			) {
				return
			}

			token, _ := extractBearerToken(r)

			identifier, err :=
				settings.selection.start(token)

			if err != nil {
				storageRequestError(w, err)
				return
			}

			writeStorageJSON(
				w,
				http.StatusAccepted,
				storageSelectionStatus{
					ID:    identifier,
					State: "selecting",
				},
			)
		}),
	)

	mux.Handle(
		"GET /api/storage/selection",
		protect(false, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			token, _ := extractBearerToken(r)

			writeStorageJSON(
				w,
				http.StatusOK,
				settings.selection.selectionStatus(token),
			)
		}),
	)

	mux.Handle(
		"POST /api/storage/confirm",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var request storageConfirmationRequest

			if !decodeStorageRequest(
				w, r, &request,
				"selection_id", "confirm",
			) {
				return
			}

			if !request.Confirm ||
				len(request.SelectionID) != encodedTokenLength {
				writeStorageError(
					w, http.StatusBadRequest,
					"explicit_confirmation_required",
				)
				return
			}

			token, _ := extractBearerToken(r)

			err := settings.selection.confirm(
				token,
				request.SelectionID,
				settings.validate,
				settings.save,
			)

			if err != nil {
				storageRequestError(w, err)
				return
			}

			writeStorageJSON(
				w, http.StatusOK, settings.status(),
			)
		}),
	)

	mux.Handle(
		"POST /api/storage/default",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var request storageDefaultRequest

			if !decodeStorageRequest(
				w, r, &request, "confirm",
			) {
				return
			}

			if !request.Confirm {
				writeStorageError(
					w, http.StatusBadRequest,
					"explicit_confirmation_required",
				)
				return
			}

			token, _ := extractBearerToken(r)

			err := settings.selection.useDefault(
				token, settings.save,
			)

			if err != nil {
				storageRequestError(w, err)
				return
			}

			writeStorageJSON(
				w, http.StatusOK, settings.status(),
			)
		}),
	)
}
