package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

type sessionUnlockRequest struct {
	PIN string `json:"pin"`
}

func sessionUnlockHandler(
	manager *sessionManager,
	store *profile.Store,
	expectedOrigin string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origins := r.Header.Values("Origin")

		if len(origins) != 1 ||
			origins[0] != expectedOrigin {
			http.Error(
				w,
				"Forbidden",
				http.StatusForbidden,
			)
			return
		}

		var request sessionUnlockRequest

		if !decodeProfileRequest(w, r, &request) {
			return
		}

		defer func() {
			request.PIN = ""
		}()

		if !profile.ValidPIN(request.PIN) {
			http.Error(
				w,
				"Invalid PIN format",
				http.StatusBadRequest,
			)
			return
		}

		token, err := manager.recoverSession(
			func() (bool, error) {
				return store.VerifyPIN(request.PIN)
			},
		)

		switch {
		case errors.Is(err, errRecoveryUnavailable):
			http.Error(
				w,
				"Session recovery unavailable",
				http.StatusConflict,
			)
			return

		case errors.Is(err, errRecoveryBusy):
			http.Error(
				w,
				"Recovery request already processing",
				http.StatusServiceUnavailable,
			)
			return

		case errors.Is(err, errIncorrectRecoveryPIN),
			errors.Is(err, profile.ErrProfileNotFound):
			http.Error(
				w,
				"Unauthorized",
				http.StatusUnauthorized,
			)
			return

		case err != nil:
			http.Error(
				w,
				"Unable to recover session",
				http.StatusInternalServerError,
			)
			return
		}

		w.Header().Set(
			"Content-Type",
			"application/json",
		)

		w.Header().Set(
			"Cache-Control",
			"no-store",
		)

		if err := json.NewEncoder(w).Encode(
			launchExchangeResponse{
				SessionToken: token,
			},
		); err != nil {
			manager.revokeMatchingSession(token)

			log.Print(
				"session recovery response write failed",
			)
		}
	}
}
