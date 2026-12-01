package server

import (
	"errors"
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

type evidenceAccessRequest struct {
	ExpectedVersion string `json:"expected_version"`
}

func registerEvidenceAccessRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *incident.Store,
	expectedOrigin string,
) {
	gate := make(chan struct{}, 1)

	verify := requirePassiveSession(
		manager,
		http.HandlerFunc(func(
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
				writeTimelineError(
					w, incident.ErrStorageUnavailable,
				)
				return
			}

			identifier := r.PathValue("id")
			eventID := r.PathValue("eventID")
			attachmentID := r.PathValue("attachmentID")

			if !timelineIDPattern.MatchString(identifier) ||
				!timelineIDPattern.MatchString(eventID) ||
				!timelineIDPattern.MatchString(attachmentID) {
				writeIncidentError(
					w, http.StatusBadRequest,
					"invalid_identifier",
					"Invalid evidence reference.",
				)
				return
			}

			var request evidenceAccessRequest

			if !decodeIncidentRequest(
				w, r, &request,
				"expected_version",
			) {
				return
			}

			if !timelineVersionPattern.MatchString(
				request.ExpectedVersion,
			) {
				writeIncidentError(
					w, http.StatusBadRequest,
					"invalid_version",
					"A valid timeline version is required.",
				)
				return
			}

			select {
			case gate <- struct{}{}:
				defer func() { <-gate }()
			default:
				writeIncidentError(
					w, http.StatusTooManyRequests,
					"evidence_access_busy",
					"Another evidence verification is in progress.",
				)
				return
			}

			action := r.PathValue("action")

			token, validToken := extractBearerToken(r)

			authorized := func() bool {
				return validToken &&
					r.Context().Err() == nil &&
					manager.verifySession(token)
			}

			var err error

			switch action {
			case "verify":
				err = store.VerifyEvidenceByID(
					identifier,
					eventID,
					attachmentID,
					request.ExpectedVersion,
				)

			case "open", "reveal":
				err = store.OpenEvidenceByID(
					identifier,
					eventID,
					attachmentID,
					request.ExpectedVersion,
					action == "reveal",
					authorized,
				)

			default:
				w.WriteHeader(http.StatusNotFound)
				return
			}

			switch {
			case errors.Is(err, incident.ErrEvidenceAccessExpired):
				writeIncidentError(
					w, http.StatusUnauthorized,
					"session_expired",
					"Investigator authorization expired.",
				)

			case errors.Is(err, incident.ErrEvidenceOpenBlocked):
				writeIncidentError(
					w, http.StatusForbidden,
					"evidence_open_blocked",
					"Direct opening is restricted. Use Reveal in Folder.",
				)

			case errors.Is(err, incident.ErrEvidenceOpenFailed):
				writeIncidentError(
					w, http.StatusServiceUnavailable,
					"evidence_open_failed",
					"The operating system could not open the evidence.",
				)

			case errors.Is(err, incident.ErrEvidenceIntegrity):
				writeIncidentError(
					w, http.StatusConflict,
					"evidence_integrity_failed",
					"Stored evidence is missing, unreadable or does not match its recorded integrity information.",
				)

			case errors.Is(err, incident.ErrEvidenceNotFound):
				writeIncidentError(
					w, http.StatusNotFound,
					"evidence_not_found",
					"Evidence attachment not found.",
				)

			case err != nil:
				writeTimelineError(w, err)

			default:
				writeIncidentJSON(
					w, http.StatusOK,
					map[string]any{
						"verified":      true,
						"action":        action,
						"attachment_id": attachmentID,
					},
				)
			}
		}),
	)

	mux.Handle(
		"POST /api/incidents/{id}/events/{eventID}/attachments/{attachmentID}/{action}",
		verify,
	)
}
