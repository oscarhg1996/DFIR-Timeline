package server

import (
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

type incidentCreateRequest struct {
	ConfirmDuplicate    bool              `json:"confirm_duplicate,omitempty"`
	ConflictFingerprint string            `json:"conflict_fingerprint,omitempty"`
	Title               string            `json:"title"`
	CaseNumber          string            `json:"case_number"`
	Description         string            `json:"description"`
	Severity            incident.Severity `json:"severity"`
	DisplayTimezone     string            `json:"display_timezone"`
}

type incidentDuplicateResponse struct {
	ConflictFingerprint string                    `json:"conflict_fingerprint,omitempty"`
	Code                string                    `json:"code"`
	Message             string                    `json:"message"`
	Matches             []incident.DuplicateMatch `json:"matches"`
	SuggestedTitle      string                    `json:"suggested_title,omitempty"`
}

func createIncidentHandler(
	store *incident.Store,
	profileStore *profile.Store,
	expectedOrigin string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origins := r.Header.Values("Origin")

		if len(origins) != 1 ||
			origins[0] != expectedOrigin {
			writeIncidentError(
				w, http.StatusForbidden,
				"forbidden_origin",
				"Invalid request origin",
			)
			return
		}

		if store == nil {
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"storage_unavailable",
				"Incident storage is unavailable",
			)
			return
		}

		var request incidentCreateRequest

		if !decodeIncidentRequest(
			w, r, &request,
			"title",
			"case_number",
			"description",
			"severity",
			"display_timezone",
			"confirm_duplicate",
			"conflict_fingerprint",
		) {
			return
		}

		if request.ConfirmDuplicate != (request.ConflictFingerprint != "") {
			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_approval",
				"Confirmation and conflict fingerprint must be supplied together",
			)
			return
		}

		if request.ConfirmDuplicate {
			fingerprint := request.ConflictFingerprint

			_, err := hex.DecodeString(fingerprint)

			if len(fingerprint) != 64 ||
				err != nil ||
				fingerprint != strings.ToLower(fingerprint) {
				writeIncidentError(
					w, http.StatusBadRequest,
					"invalid_approval",
					"Invalid conflict fingerprint",
				)
				return
			}
		}

		if profileStore == nil {
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"profile_unavailable",
				"Investigator profile unavailable",
			)
			return
		}

		investigator, err := profileStore.Load()

		if errors.Is(err, profile.ErrProfileNotFound) {
			writeIncidentError(
				w, http.StatusConflict,
				"profile_required",
				"Configure an investigator profile first",
			)
			return
		}

		if err != nil {
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"profile_unavailable",
				"Unable to load investigator profile",
			)
			return
		}

		record, err := incident.New(
			incident.CreateInput{
				Title:           request.Title,
				CaseNumber:      request.CaseNumber,
				Description:     request.Description,
				Severity:        request.Severity,
				DisplayTimezone: request.DisplayTimezone,
			},
			investigator,
		)

		if err != nil {
			switch {
			case errors.Is(err, incident.ErrInvalidTitle),
				errors.Is(err, incident.ErrInvalidCaseNumber),
				errors.Is(err, incident.ErrInvalidDescription),
				errors.Is(err, incident.ErrInvalidSeverity),
				errors.Is(err, incident.ErrInvalidTimezone):

				writeIncidentError(
					w, http.StatusBadRequest,
					"invalid_incident",
					"Invalid incident metadata",
				)

			default:
				writeIncidentError(
					w, http.StatusInternalServerError,
					"creation_failed",
					"Unable to initialize investigation",
				)
			}

			return
		}

		// Prepare the response token before persistence.
		token, err := incident.RecordVersion(record)

		if err != nil {
			writeIncidentError(
				w, http.StatusInternalServerError,
				"creation_failed",
				"Unable to initialize investigation",
			)
			return
		}

		_, err = store.CreateWithApproval(
			record,
			request.ConflictFingerprint,
		)

		var duplicate *incident.DuplicateError

		switch {
		case errors.As(err, &duplicate):
			if len(duplicate.Matches) == 0 {
				writeIncidentError(
					w, http.StatusConflict,
					"duplicate_conflict_changed",
					"Duplicate conflicts changed. Review and submit again.",
				)
				return
			}
			writeIncidentJSON(
				w,
				http.StatusConflict,
				incidentDuplicateResponse{
					Code:                "duplicate_incident",
					Message:             "Matching investigation already exists",
					Matches:             duplicate.Matches,
					SuggestedTitle:      duplicate.SuggestedTitle,
					ConflictFingerprint: duplicate.Fingerprint,
				},
			)

		case errors.Is(err, incident.ErrIncidentDirectoryExists),
			errors.Is(err, incident.ErrDuplicateIncidentID):

			writeIncidentError(
				w, http.StatusConflict,
				"identity_conflict",
				"Incident identifier conflict",
			)

		case err != nil:
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"creation_failed",
				"Unable to persist investigation",
			)

		default:
			w.Header().Set(
				"Location",
				"/api/incidents/"+record.ID,
			)

			writeIncidentJSON(
				w,
				http.StatusCreated,
				incident.VersionedIncident{
					Record:       record,
					VersionToken: token,
				},
			)
		}
	}
}
