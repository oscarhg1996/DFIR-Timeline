package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

type incidentCatalogResponse struct {
	Incidents []incidentCatalogEntryResponse `json:"incidents"`
}

type incidentErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeIncidentJSON(
	w http.ResponseWriter,
	status int,
	response any,
) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(response)
}

func writeIncidentError(
	w http.ResponseWriter,
	status int,
	code string,
	message string,
) {
	writeIncidentJSON(
		w,
		status,
		incidentErrorResponse{
			Code:    code,
			Message: message,
		},
	)
}

func listIncidentsHandler(
	store *incident.Store,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			writeIncidentError(
				w,
				http.StatusServiceUnavailable,
				"storage_unavailable",
				"Incident storage is unavailable",
			)
			return
		}
		catalog, err := store.Catalog()

		if err != nil {
			writeIncidentError(
				w,
				http.StatusServiceUnavailable,
				"storage_unavailable",
				"Unable to discover investigations",
			)
			return
		}

		writeIncidentJSON(
			w,
			http.StatusOK,
			newIncidentCatalogResponse(catalog),
		)
	}
}

func getIncidentHandler(
	store *incident.Store,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			writeIncidentError(
				w,
				http.StatusServiceUnavailable,
				"storage_unavailable",
				"Incident storage is unavailable",
			)
			return
		}
		identifier := r.PathValue("id")

		record, err := store.LoadByID(identifier)

		switch {
		case errors.Is(err, incident.ErrInvalidID):
			writeIncidentError(
				w,
				http.StatusBadRequest,
				"invalid_incident_id",
				"Invalid incident identifier",
			)

		case errors.Is(err, incident.ErrIncidentNotFound):
			writeIncidentError(
				w,
				http.StatusNotFound,
				"incident_not_found",
				"Investigation not found",
			)

		case errors.Is(err, incident.ErrIncidentRecoveryRequired):
			writeIncidentError(
				w,
				http.StatusConflict,
				"recovery_required",
				"Investigation requires recovery inspection",
			)

		case errors.Is(err, incident.ErrIncidentIdentityConflict):
			writeIncidentError(
				w,
				http.StatusConflict,
				"identity_conflict",
				"Investigation identifier is ambiguous",
			)

		case err != nil:
			writeIncidentError(
				w,
				http.StatusServiceUnavailable,
				"storage_unavailable",
				"Unable to open investigation",
			)

		default:
			writeIncidentJSON(
				w,
				http.StatusOK,
				newIncidentRecordResponse(record),
			)
		}
	}
}
