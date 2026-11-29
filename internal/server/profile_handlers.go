package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
)

const maxProfileRequestSize = 4096

type profileResponse struct {
	Configured   bool                  `json:"configured"`
	Investigator *profile.Investigator `json:"investigator,omitempty"`
}

type profileSetupRequest struct {
	FirstName  string `json:"first_name"`
	LastName   string `json:"last_name"`
	PIN        string `json:"pin"`
	ConfirmPIN string `json:"confirm_pin"`
}

// getProfileHandler returns public investigator information.
func getProfileHandler(store *profile.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		investigator, err := store.Load()

		if errors.Is(err, profile.ErrProfileNotFound) {
			writeProfileJSON(
				w,
				http.StatusOK,
				profileResponse{Configured: false},
			)
			return
		}

		if err != nil {
			http.Error(
				w,
				"Unable to load investigator profile",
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

// setupProfileHandler creates the initial investigator profile.
func setupProfileHandler(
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

		var request profileSetupRequest

		if !decodeProfileRequest(w, r, &request) {
			return
		}

		if !profile.ValidPIN(request.PIN) ||
			request.PIN != request.ConfirmPIN {
			http.Error(
				w,
				"Invalid PIN or PIN confirmation",
				http.StatusBadRequest,
			)
			return
		}

		investigator, err := store.Create(
			request.FirstName,
			request.LastName,
			request.PIN,
		)

		request.PIN = ""
		request.ConfirmPIN = ""

		switch {
		case errors.Is(err, profile.ErrProfileExists):
			http.Error(
				w,
				"Investigator profile already exists",
				http.StatusConflict,
			)
			return

		case errors.Is(err, profile.ErrInvalidName),
			errors.Is(err, profile.ErrInvalidPIN):
			http.Error(
				w,
				"Invalid profile information",
				http.StatusBadRequest,
			)
			return

		case err != nil:
			http.Error(
				w,
				"Unable to create investigator profile",
				http.StatusInternalServerError,
			)
			return
		}

		writeProfileJSON(
			w,
			http.StatusCreated,
			profileResponse{
				Configured:   true,
				Investigator: &investigator,
			},
		)
	}
}

func decodeProfileRequest(
	w http.ResponseWriter,
	r *http.Request,
	destination any,
) bool {
	contentTypes := r.Header.Values("Content-Type")

	if len(contentTypes) != 1 {
		http.Error(
			w,
			"Unsupported Media Type",
			http.StatusUnsupportedMediaType,
		)
		return false
	}

	mediaType, _, err := mime.ParseMediaType(contentTypes[0])

	if err != nil || mediaType != "application/json" {
		http.Error(
			w,
			"Unsupported Media Type",
			http.StatusUnsupportedMediaType,
		)
		return false
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		maxProfileRequestSize,
	)

	data, err := io.ReadAll(r.Body)

	if err != nil {
		var sizeError *http.MaxBytesError

		if errors.As(err, &sizeError) {
			http.Error(
				w,
				"Request Entity Too Large",
				http.StatusRequestEntityTooLarge,
			)
		} else {
			http.Error(
				w,
				"Bad Request",
				http.StatusBadRequest,
			)
		}

		return false
	}

	defer clear(data)

	if strictjson.Validate(data) != nil {
		http.Error(
			w,
			"Invalid JSON request",
			http.StatusBadRequest,
		)
		return false
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		http.Error(
			w,
			"Invalid request",
			http.StatusBadRequest,
		)
		return false
	}

	return true
}

func writeProfileJSON(
	w http.ResponseWriter,
	status int,
	response profileResponse,
) {
	w.Header().Set(
		"Content-Type",
		"application/json",
	)

	w.Header().Set(
		"Cache-Control",
		"no-store",
	)

	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(response)
}
