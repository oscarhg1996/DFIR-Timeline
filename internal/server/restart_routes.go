package server

import (
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

type applicationRestartRequest struct {
	Confirm bool `json:"confirm"`
}

func registerRestartRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	profileStore *profile.Store,
	storage *storageSettings,
	coordinator *restartCoordinator,
	expectedOrigin string,
) {
	handler := http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if !validateSettingsOrigin(
				w, r, expectedOrigin,
			) {
				return
			}

			if profileStore == nil ||
				storage == nil ||
				storage.selection == nil ||
				coordinator == nil {
				writeStorageError(
					w,
					http.StatusServiceUnavailable,
					"restart_unavailable",
				)
				return
			}

			if _, err := profileStore.Load(); err != nil {
				writeStorageError(
					w,
					http.StatusConflict,
					"profile_unavailable",
				)
				return
			}

			var request applicationRestartRequest

			if !decodeStorageRequest(
				w, r, &request, "confirm",
			) {
				return
			}

			if !request.Confirm {
				writeStorageError(
					w,
					http.StatusBadRequest,
					"explicit_confirmation_required",
				)
				return
			}

			token, valid := extractBearerToken(r)

			if !valid || !manager.verifySession(token) {
				http.Error(
					w,
					"Unauthorized",
					http.StatusUnauthorized,
				)
				return
			}

			selection := storage.selection

			selection.mu.Lock()
			defer selection.mu.Unlock()

			if selection.closed || selection.busy {
				writeStorageError(
					w,
					http.StatusConflict,
					"storage_operation_pending",
				)
				return
			}

			if !coordinator.requestRestart() {
				writeStorageError(
					w,
					http.StatusConflict,
					"application_operation_pending",
				)
				return
			}

			selection.closed = true
			selection.clearLocked()

			writeStorageJSON(
				w,
				http.StatusAccepted,
				map[string]string{
					"status": "restarting",
				},
			)
		},
	)

	mux.Handle(
		"POST /api/application/restart",
		requirePassiveSession(manager, handler),
	)
}
