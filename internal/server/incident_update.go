package server

import (
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

type incidentUpdateRequest struct {
	ConfirmDuplicate    bool   `json:"confirm_duplicate,omitempty"`
	ConflictFingerprint string `json:"conflict_fingerprint,omitempty"`
	ExpectedRevision    string `json:"expected_revision"`
	ExpectedVersion     string `json:"expected_version"`

	Title           *string               `json:"title"`
	CaseNumber      *string               `json:"case_number"`
	Description     *string               `json:"description"`
	Severity        *incident.Severity    `json:"severity"`
	Status          *incident.Status      `json:"status"`
	Disposition     *incident.Disposition `json:"disposition"`
	DisplayTimezone *string               `json:"display_timezone"`
}

type incidentUpdateResponse struct {
	incident.VersionedIncident

	RevisionExact string                   `json:"revision_exact"`
	Maintenance   incident.RetentionResult `json:"maintenance"`
}

type incidentRevisionConflictResponse struct {
	Code             string `json:"code"`
	Message          string `json:"message"`
	ExpectedRevision string `json:"expected_revision"`
	CurrentRevision  string `json:"current_revision"`
}

func updateIncidentHandler(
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

		var request incidentUpdateRequest

		if !decodeIncidentRequest(
			w, r, &request,
			"expected_revision",
			"expected_version",
			"title",
			"case_number",
			"description",
			"severity",
			"status",
			"disposition",
			"display_timezone",
			"confirm_duplicate",
			"conflict_fingerprint",
		) {
			return
		}

		if !validateDuplicateApproval(
			w,
			request.ConfirmDuplicate,
			request.ConflictFingerprint,
		) {
			return
		}

		if request.Title == nil ||
			request.CaseNumber == nil ||
			request.Description == nil ||
			request.Severity == nil ||
			request.Status == nil ||
			request.Disposition == nil ||
			request.DisplayTimezone == nil {
			writeIncidentError(
				w, http.StatusBadRequest,
				"missing_fields",
				"All editable metadata fields are required",
			)
			return
		}

		revision, err := strconv.ParseUint(
			request.ExpectedRevision,
			10,
			64,
		)

		if err != nil ||
			revision == 0 ||
			strconv.FormatUint(revision, 10) !=
				request.ExpectedRevision {
			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_revision",
				"Invalid expected revision",
			)
			return
		}

		version := request.ExpectedVersion

		_, err = hex.DecodeString(version)

		if len(version) != 64 ||
			err != nil ||
			version != strings.ToLower(version) {
			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_version",
				"Invalid expected version token",
			)
			return
		}

		if profileStore == nil {
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"profile_unavailable",
				"Investigator profile unavailable",
			)
			return
		}

		_, err = profileStore.Load()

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

		input := incident.UpdateInput{
			Title:           *request.Title,
			CaseNumber:      *request.CaseNumber,
			Description:     *request.Description,
			Severity:        *request.Severity,
			Status:          *request.Status,
			Disposition:     *request.Disposition,
			DisplayTimezone: *request.DisplayTimezone,
		}

		result, maintenance, err := store.UpdateByIDWithApproval(
			r.PathValue("id"),
			revision,
			version,
			input,
			request.ConflictFingerprint,
		)

		var revisionConflict *incident.RevisionConflictError
		var duplicate *incident.DuplicateError

		switch {
		case err == nil:
			writeIncidentJSON(
				w,
				http.StatusOK,
				incidentUpdateResponse{
					VersionedIncident: result,
					RevisionExact: strconv.FormatUint(
						result.Record.Revision, 10,
					),
					Maintenance: maintenance,
				},
			)

		case errors.As(err, &revisionConflict):
			writeIncidentJSON(
				w,
				http.StatusConflict,
				incidentRevisionConflictResponse{
					Code:    "revision_conflict",
					Message: "Investigation changed since it was loaded",
					ExpectedRevision: strconv.FormatUint(
						revisionConflict.Expected, 10,
					),
					CurrentRevision: strconv.FormatUint(
						revisionConflict.Current, 10,
					),
				},
			)

		case errors.Is(err, incident.ErrRecordVersionConflict):
			writeIncidentError(
				w, http.StatusConflict,
				"version_conflict",
				"Investigation content changed since it was loaded",
			)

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

		case errors.Is(err, incident.ErrInvalidID):
			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_incident_id",
				"Invalid incident identifier",
			)

		case errors.Is(err, incident.ErrIncidentNotFound):
			writeIncidentError(
				w, http.StatusNotFound,
				"incident_not_found",
				"Investigation not found",
			)

		case errors.Is(err, incident.ErrIncidentRecoveryRequired):
			writeIncidentError(
				w, http.StatusConflict,
				"recovery_required",
				"Investigation requires recovery inspection",
			)

		case errors.Is(err, incident.ErrIncidentIdentityConflict):
			writeIncidentError(
				w, http.StatusConflict,
				"identity_conflict",
				"Incident identifier is ambiguous",
			)

		case errors.Is(err, incident.ErrRevisionExhausted):
			writeIncidentError(
				w, http.StatusConflict,
				"revision_exhausted",
				"Investigation revision limit reached",
			)

		case errors.Is(err, incident.ErrInvalidTimestamp):
			writeIncidentError(
				w, http.StatusConflict,
				"timestamp_conflict",
				"Unable to assign a valid modification timestamp",
			)

		case errors.Is(err, incident.ErrInvalidTitle),
			errors.Is(err, incident.ErrInvalidCaseNumber),
			errors.Is(err, incident.ErrInvalidDescription),
			errors.Is(err, incident.ErrInvalidSeverity),
			errors.Is(err, incident.ErrInvalidStatus),
			errors.Is(err, incident.ErrInvalidDisposition),
			errors.Is(err, incident.ErrInvalidTimezone):

			writeIncidentError(
				w, http.StatusBadRequest,
				"invalid_incident",
				"Invalid incident metadata",
			)

		default:
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"update_failed",
				"Unable to persist investigation update",
			)
		}
	}
}
