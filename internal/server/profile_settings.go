package server

import (
	"errors"
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

type profileNameRequest struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type profilePINRequest struct {
	CurrentPIN string `json:"current_pin"`
	NewPIN     string `json:"new_pin"`
	ConfirmPIN string `json:"confirm_pin"`
}

func validateSettingsOrigin(
	w http.ResponseWriter,
	r *http.Request,
	expectedOrigin string,
) bool {
	origins := r.Header.Values("Origin")

	if len(origins) != 1 ||
		origins[0] != expectedOrigin {
		http.Error(
			w,
			"Forbidden",
			http.StatusForbidden,
		)
		return false
	}

	return true
}

func updateProfileNameHandler(
	store *profile.Store,
	expectedOrigin string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !validateSettingsOrigin(
			w, r, expectedOrigin,
		) {
			return
		}

		var request profileNameRequest

		if !decodeProfileRequest(w, r, &request) {
			return
		}

		investigator, err := store.UpdateName(
			request.FirstName,
			request.LastName,
		)

		switch {
		case errors.Is(err, profile.ErrInvalidName):
			http.Error(
				w,
				"Invalid investigator name",
				http.StatusBadRequest,
			)
			return

		case errors.Is(err, profile.ErrProfileNotFound):
			http.Error(
				w,
				"Investigator profile not configured",
				http.StatusConflict,
			)
			return

		case err != nil:
			http.Error(
				w,
				"Unable to update investigator profile",
				http.StatusInternalServerError,
			)
			return
		}

		writeProfileJSON(
			w,
			http.StatusOK,
			profileResponse{
				Configured:   true,
				Investigator: &investigator,
			},
		)
	}
}

func changeProfilePINHandler(
	store *profile.Store,
	expectedOrigin string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !validateSettingsOrigin(
			w, r, expectedOrigin,
		) {
			return
		}

		var request profilePINRequest

		defer func() {
			request.CurrentPIN = ""
			request.NewPIN = ""
			request.ConfirmPIN = ""
		}()

		if !decodeProfileRequest(w, r, &request) {
			return
		}

		if !profile.ValidPIN(request.CurrentPIN) ||
			!profile.ValidPIN(request.NewPIN) ||
			request.NewPIN != request.ConfirmPIN {
			http.Error(
				w,
				"Invalid PIN or PIN confirmation",
				http.StatusBadRequest,
			)
			return
		}

		err := store.ChangePIN(
			request.CurrentPIN,
			request.NewPIN,
		)

		switch {
		case errors.Is(err, profile.ErrIncorrectPIN):
			http.Error(
				w,
				"Current PIN is incorrect",
				http.StatusForbidden,
			)
			return

		case errors.Is(err, profile.ErrInvalidPIN):
			http.Error(
				w,
				"Invalid PIN",
				http.StatusBadRequest,
			)
			return

		case errors.Is(err, profile.ErrProfileNotFound):
			http.Error(
				w,
				"Investigator profile not configured",
				http.StatusConflict,
			)
			return

		case err != nil:
			http.Error(
				w,
				"Unable to update application PIN",
				http.StatusInternalServerError,
			)
			return
		}

		w.Header().Set(
			"Cache-Control",
			"no-store",
		)

		w.WriteHeader(http.StatusNoContent)
	}
}
