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

type incidentRestoreRequest struct {
	ConfirmRestore bool                  `json:"confirm_restore"`
	Kind           incident.RecoveryKind `json:"kind"`
	Filename       string                `json:"filename"`
	SHA256         string                `json:"sha256"`
	CurrentSHA256  *string               `json:"current_sha256"`
	CurrentProblem *string               `json:"current_problem"`
}

type incidentRestoreResponse struct {
	incidentRecordResponse

	SourceRevisionExact string                   `json:"source_revision_exact"`
	OriginalPreserved   bool                     `json:"original_preserved"`
	Maintenance         incident.RetentionResult `json:"maintenance"`
}

func validRecoveryDigest(value string) bool {
	if len(value) != 64 ||
		value != strings.ToLower(value) {
		return false
	}

	_, err := hex.DecodeString(value)

	return err == nil
}

func validateRestoreRequest(
	w http.ResponseWriter,
	request incidentRestoreRequest,
) bool {
	if !request.ConfirmRestore {
		writeIncidentError(
			w, http.StatusBadRequest,
			"confirmation_required",
			"Explicit restoration confirmation is required",
		)
		return false
	}

	if request.Kind != incident.RecoverySnapshot &&
		request.Kind != incident.RecoveryPending {
		writeIncidentError(
			w, http.StatusBadRequest,
			"invalid_recovery_kind",
			"Invalid recovery candidate type",
		)
		return false
	}

	if request.Filename == "" ||
		len(request.Filename) > 128 ||
		strings.ContainsAny(request.Filename, "/\\:") ||
		strings.Contains(request.Filename, "..") ||
		!strings.HasSuffix(request.Filename, ".json") {
		writeIncidentError(
			w, http.StatusBadRequest,
			"invalid_candidate",
			"Invalid recovery candidate identifier",
		)
		return false
	}

	if !validRecoveryDigest(request.SHA256) {
		writeIncidentError(
			w, http.StatusBadRequest,
			"invalid_digest",
			"Invalid recovery candidate digest",
		)
		return false
	}

	if request.CurrentSHA256 == nil ||
		request.CurrentProblem == nil {
		writeIncidentError(
			w, http.StatusBadRequest,
			"missing_current_state",
			"Previously inspected incident state is required",
		)
		return false
	}

	currentHash := *request.CurrentSHA256
	currentProblem := *request.CurrentProblem

	if currentProblem == "file_missing" {
		if currentHash == "" {
			return true
		}
	} else if validRecoveryDigest(currentHash) {
		switch currentProblem {
		case "",
			"invalid_record",
			"incident_id_mismatch":
			return true
		}
	}

	writeIncidentError(
		w, http.StatusBadRequest,
		"invalid_current_state",
		"Current incident state cannot be safely restored",
	)

	return false
}

func restoreIncidentHandler(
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

		var request incidentRestoreRequest

		if !decodeIncidentRequest(
			w, r, &request,
			"confirm_restore",
			"kind",
			"filename",
			"sha256",
			"current_sha256",
			"current_problem",
		) {
			return
		}

		if !validateRestoreRequest(w, request) {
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

		_, err := profileStore.Load()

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

		result, maintenance, err := store.RestoreByID(
			r.PathValue("id"),
			incident.RestoreInput{
				Kind:           request.Kind,
				Filename:       request.Filename,
				SHA256:         request.SHA256,
				CurrentSHA256:  *request.CurrentSHA256,
				CurrentProblem: *request.CurrentProblem,
			},
		)

		switch {
		case err == nil:
			token, tokenErr := incident.RecordVersion(
				result.Record,
			)

			if tokenErr != nil {
				writeIncidentError(
					w, http.StatusInternalServerError,
					"restore_response_failed",
					"Restoration completed but its response could not be prepared. Reload the investigation.",
				)
				return
			}

			writeIncidentJSON(
				w,
				http.StatusOK,
				incidentRestoreResponse{
					incidentRecordResponse: newIncidentRecordResponse(
						incident.VersionedIncident{
							Record:       result.Record,
							VersionToken: token,
						},
					),
					SourceRevisionExact: strconv.FormatUint(
						result.SourceRevision, 10,
					),
					OriginalPreserved: result.PreservedOriginal != "",
					Maintenance:       maintenance,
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

		case errors.Is(err, incident.ErrIncidentIdentityConflict):
			writeIncidentError(
				w, http.StatusConflict,
				"identity_conflict",
				"Investigation identifier is ambiguous",
			)

		case errors.Is(err, incident.ErrRecoveryCurrentChanged):
			writeIncidentError(
				w, http.StatusConflict,
				"recovery_current_changed",
				"Current incident changed. Inspect recovery files again.",
			)

		case errors.Is(err, incident.ErrRecoveryCandidateChanged),
			errors.Is(err, incident.ErrRecoveryCandidateNotFound):
			writeIncidentError(
				w, http.StatusConflict,
				"recovery_candidate_changed",
				"Recovery candidate changed or is unavailable. Inspect again.",
			)

		case errors.Is(err, incident.ErrRecoveryScanLimit):
			writeIncidentError(
				w, http.StatusConflict,
				"recovery_scan_limit",
				"Recovery inspection exceeds the supported limit",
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
				"Unable to assign a valid restoration timestamp",
			)

		case errors.Is(err, incident.ErrRecoveryPreservationFailed):
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"preservation_failed",
				"Unable to preserve the original incident",
			)

		default:
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"restore_failed",
				"Unable to restore investigation",
			)
		}
	}
}
