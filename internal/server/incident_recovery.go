package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

type incidentRecoveryCandidateResponse struct {
	Filename      string                `json:"filename"`
	Kind          incident.RecoveryKind `json:"kind"`
	Valid         bool                  `json:"valid"`
	RevisionExact string                `json:"revision_exact,omitempty"`
	SHA256        string                `json:"sha256,omitempty"`
	Problem       string                `json:"problem,omitempty"`
	Title         string                `json:"title,omitempty"`
	CaseNumber    string                `json:"case_number,omitempty"`
	UpdatedAt     *time.Time            `json:"updated_at,omitempty"`
}

type incidentRecoveryResponse struct {
	IncidentID string                              `json:"incident_id"`
	Current    incidentRecoveryCandidateResponse   `json:"current"`
	Candidates []incidentRecoveryCandidateResponse `json:"candidates"`
}

func newRecoveryCandidateResponse(
	candidate incident.RecoveryCandidate,
) incidentRecoveryCandidateResponse {
	result := incidentRecoveryCandidateResponse{
		Filename: candidate.Filename,
		Kind:     candidate.Kind,
		Valid:    candidate.Valid,
		SHA256:   candidate.SHA256,
		Problem:  candidate.Problem,
	}

	if candidate.Valid && candidate.Record != nil {
		result.RevisionExact = strconv.FormatUint(
			candidate.Revision, 10,
		)

		result.Title = candidate.Record.Metadata.Title
		result.CaseNumber = candidate.Record.Metadata.CaseNumber

		updatedAt := candidate.Record.UpdatedAt
		result.UpdatedAt = &updatedAt
	}

	return result
}

func newIncidentRecoveryResponse(
	identifier string,
	inspection incident.RecoveryInspection,
) incidentRecoveryResponse {
	result := incidentRecoveryResponse{
		IncidentID: identifier,
		Current: newRecoveryCandidateResponse(
			inspection.Current,
		),
		Candidates: make(
			[]incidentRecoveryCandidateResponse,
			0,
			len(inspection.Candidates),
		),
	}

	for _, candidate := range inspection.Candidates {
		result.Candidates = append(
			result.Candidates,
			newRecoveryCandidateResponse(candidate),
		)
	}

	return result
}

func inspectIncidentRecoveryHandler(
	store *incident.Store,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"storage_unavailable",
				"Incident storage is unavailable",
			)
			return
		}

		identifier := r.PathValue("id")

		inspection, err := store.InspectRecoveryByID(
			identifier,
		)

		switch {
		case err == nil:
			writeIncidentJSON(
				w,
				http.StatusOK,
				newIncidentRecoveryResponse(
					identifier,
					inspection,
				),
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

		case errors.Is(err, incident.ErrRecoveryScanLimit):
			writeIncidentError(
				w, http.StatusConflict,
				"recovery_scan_limit",
				"Recovery inspection exceeds the supported limit",
			)

		default:
			writeIncidentError(
				w, http.StatusServiceUnavailable,
				"recovery_inspection_failed",
				"Unable to inspect investigation recovery files",
			)
		}
	}
}
