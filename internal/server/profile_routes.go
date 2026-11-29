package server

import (
	"net/http"

	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

func registerProfileRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *profile.Store,
	expectedOrigin string,
) {
	mux.HandleFunc(
		"POST /api/session/unlock",
		sessionUnlockHandler(
			manager,
			store,
			expectedOrigin,
		),
	)

	mux.Handle(
		"GET /api/profile",
		requirePassiveSession(
			manager,
			getProfileHandler(store),
		),
	)

	mux.Handle(
		"POST /api/profile/setup",
		requirePassiveSession(
			manager,
			setupProfileHandler(
				store,
				expectedOrigin,
			),
		),
	)
}
