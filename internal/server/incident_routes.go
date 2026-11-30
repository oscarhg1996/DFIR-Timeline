package server

import (
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

func registerIncidentRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *incident.Store,
	profileStore *profile.Store,
	expectedOrigin string,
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

	mux.Handle(
		"POST /api/incidents",
		requirePassiveSession(
			manager,
			createIncidentHandler(
				store,
				profileStore,
				expectedOrigin,
			),
		),
	)

	mux.Handle(
		"PUT /api/incidents/{id}",
		requirePassiveSession(
			manager,
			updateIncidentHandler(
				store,
				profileStore,
				expectedOrigin,
			),
		),
	)

	mux.Handle(
		"GET /api/incidents/{id}/recovery",
		requirePassiveSession(
			manager,
			inspectIncidentRecoveryHandler(store),
		),
	)

	mux.Handle(
		"POST /api/incidents/{id}/restore",
		requirePassiveSession(
			manager,
			restoreIncidentHandler(
				store,
				profileStore,
				expectedOrigin,
			),
		),
	)

	registerTimelineAuditRoutes(mux, manager, store)
	registerTimelineRoutes(
		mux,
		manager,
		store,
		profileStore,
		expectedOrigin,
	)
}
