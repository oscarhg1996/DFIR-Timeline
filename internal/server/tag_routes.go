package server

import (
	"context"
	"errors"
	"github.com/oscarhg1996/DFIR-Timeline/internal/attack"
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/tagbank"
	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

type tagCreateRequest struct {
	Name string `json:"name"`
}

type tagListResponse struct {
	Tags []string `json:"tags"`
}

type tagCreateResponse struct {
	Name    string `json:"name"`
	Created bool   `json:"created"`
}

func writeTagError(w http.ResponseWriter, err error) {
	status := http.StatusServiceUnavailable
	code := "tag_bank_unavailable"
	message := "The global tag bank is unavailable."

	switch {
	case errors.Is(err, timeline.ErrInvalidTag):
		status = http.StatusBadRequest
		code = "invalid_tag"
		message = "Enter a valid tag name."

	case errors.Is(err, tagbank.ErrBankLimit):
		status = http.StatusConflict
		code = "tag_bank_limit"
		message = "The global tag bank capacity has been reached."

	case errors.Is(err, tagbank.ErrInvalidBank):
		status = http.StatusConflict
		code = "tag_bank_recovery_required"
		message = "The stored tag bank requires recovery review."

	case errors.Is(err, incident.ErrEvidenceAccessExpired):
		status = http.StatusUnauthorized
		code = "session_expired"
		message = "Investigator authorization expired."

	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		status = http.StatusRequestTimeout
		code = "request_cancelled"
		message = "The tag operation was cancelled."
	}

	writeIncidentError(w, status, code, message)
}

func registerTagRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *tagbank.Store,
	expectedOrigin string,
) {
	mux.Handle(
		"GET /api/attack/catalog",
		requirePassiveSession(manager, http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			catalog, err := attack.Load()

			if err != nil {
				writeIncidentError(
					w,
					http.StatusServiceUnavailable,
					"attack_catalog_unavailable",
					"The embedded ATT&CK catalog is unavailable.",
				)
				return
			}

			writeIncidentJSON(
				w, http.StatusOK, catalog,
			)
		})),
	)

	mux.Handle(
		"GET /api/tags",
		requirePassiveSession(manager, http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if store == nil {
				writeTagError(w, nil)
				return
			}

			values, err := store.List()

			if err != nil {
				writeTagError(w, err)
				return
			}

			writeIncidentJSON(
				w, http.StatusOK,
				tagListResponse{Tags: values},
			)
		})),
	)

	mux.Handle(
		"POST /api/tags",
		requirePassiveSession(manager, http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			origins := r.Header.Values("Origin")

			if len(origins) != 1 ||
				origins[0] != expectedOrigin {
				writeIncidentError(
					w, http.StatusForbidden,
					"forbidden_origin",
					"Invalid request origin.",
				)
				return
			}

			if store == nil {
				writeTagError(w, nil)
				return
			}

			r.Body = http.MaxBytesReader(w, r.Body, 4096)

			var request tagCreateRequest

			if !decodeIncidentRequest(
				w, r, &request, "name",
			) {
				return
			}

			if !timeline.ValidTag(request.Name) {
				writeTagError(w, timeline.ErrInvalidTag)
				return
			}

			token, valid := extractBearerToken(r)

			if !valid {
				writeTagError(
					w, incident.ErrEvidenceAccessExpired,
				)
				return
			}

			var canonical string
			var created bool

			err := manager.commitEvidence(
				r.Context(), token,
				func() error {
					var err error

					canonical, created, err =
						store.Add(request.Name)

					return err
				},
			)

			if err != nil {
				writeTagError(w, err)
				return
			}

			status := http.StatusOK

			if created {
				status = http.StatusCreated
			}

			writeIncidentJSON(
				w, status,
				tagCreateResponse{
					Name:    canonical,
					Created: created,
				},
			)
		})),
	)
}
