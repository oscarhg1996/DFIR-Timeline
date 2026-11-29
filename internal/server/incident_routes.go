package server

import (
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
)

func registerIncidentRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *incident.Store,
) {
	mux.Handle(
		"GET /api/incidents",
		requirePassiveSession(
			manager,
			listIncidentsHandler(store),
		),
	)

	mux.Handle(
		"GET /api/incidents/{id}",
		requirePassiveSession(
			manager,
			getIncidentHandler(store),
		),
	)
}
