package server

import (
	"strconv"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

// incidentRecordResponse provides an exact revision
// representation without modifying the persisted schema.
type incidentRecordResponse struct {
	incident.VersionedIncident

	RevisionExact string `json:"revision_exact"`
}

func newIncidentRecordResponse(
	record incident.VersionedIncident,
) incidentRecordResponse {
	return incidentRecordResponse{
		VersionedIncident: record,
		RevisionExact: strconv.FormatUint(
			record.Record.Revision, 10,
		),
	}
}

// incidentCatalogEntryResponse preserves discovery metadata
// and provides exact revisions for available investigations.
type incidentCatalogEntryResponse struct {
	incident.CatalogEntry

	RevisionExact string `json:"revision_exact,omitempty"`
}

func newIncidentCatalogResponse(
	catalog []incident.CatalogEntry,
) incidentCatalogResponse {
	entries := make(
		[]incidentCatalogEntryResponse,
		0,
		len(catalog),
	)

	for _, entry := range catalog {
		result := incidentCatalogEntryResponse{
			CatalogEntry: entry,
		}

		if entry.State == incident.CatalogAvailable &&
			entry.Revision != 0 {
			result.RevisionExact = strconv.FormatUint(
				entry.Revision, 10,
			)
		}

		entries = append(entries, result)
	}

	return incidentCatalogResponse{
		Incidents: entries,
	}
}
