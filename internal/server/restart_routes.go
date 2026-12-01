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
	registerLifecycleRoute(
		mux, manager, profileStore, storage,
		coordinator, expectedOrigin, false,
	)

	registerLifecycleRoute(
		mux, manager, profileStore, storage,
		coordinator, expectedOrigin, true,
	)
}

func registerLifecycleRoute(
	mux *http.ServeMux,
	manager *sessionManager,
	profileStore *profile.Store,
	storage *storageSettings,
	coordinator *restartCoordinator,
	expectedOrigin string,
	exit bool,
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

			var accepted bool

			if exit {
				accepted = coordinator.requestExit()
			} else {
				accepted = coordinator.requestRestart()
			}

			if !accepted {
				writeStorageError(
					w,
					http.StatusConflict,
					"application_operation_pending",
				)
				return
			}

			selection.closed = true
			selection.clearLocked()

			lifecycleStatus := "restarting"

			if exit {
				lifecycleStatus = "exiting"
			}

			writeStorageJSON(
				w,
				http.StatusAccepted,
				map[string]string{
					"status": lifecycleStatus,
				},
			)
		},
	)

	route := "POST /api/application/restart"

	if exit {
		route = "POST /api/application/exit"
	}

	mux.Handle(
		route,
		requirePassiveSession(manager, handler),
	)
}
