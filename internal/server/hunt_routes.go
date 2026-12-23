package server

import (
	"context"

	"errors"
	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"net/http"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
)

type huntCommitGuardKey struct{}

func huntCommitGuard(r *http.Request) hunt.EvidenceCommitGuard {
	guard, ok := r.Context().Value(
		huntCommitGuardKey{},
	).(hunt.EvidenceCommitGuard)

	if !ok || guard == nil {
		return func(func() error) error {
			return incident.ErrEvidenceAccessExpired
		}
	}

	return guard
}

type huntCreateRequest struct {
	Title      string `json:"title"`
	CaseNumber string `json:"case_number"`
	Objective  string `json:"objective"`
	Scope      string `json:"scope"`
}

type huntCatalogEntry struct {
	ID         string      `json:"hunt_id"`
	Title      string      `json:"title"`
	CaseNumber string      `json:"case_number"`
	Status     hunt.Status `json:"status"`
	Revision   uint64      `json:"revision"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

func writeHuntError(
	w http.ResponseWriter,
	status int,
	code string,
	message string,
) {
	writeIncidentError(w, status, code, message)
}

func writeHuntJSON(
	w http.ResponseWriter,
	status int,
	value any,
) {
	writeIncidentJSON(w, status, value)
}

func writeHuntStoreError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, hunt.ErrHuntNotFound),
		errors.Is(err, hunt.ErrActivityNotFound):

		writeHuntError(
			w, http.StatusNotFound,
			"hunt_not_found",
			"Requested hunt or activity was not found",
		)

	case errors.Is(err, incident.ErrEvidenceAccessExpired):
		writeHuntError(
			w, http.StatusUnauthorized,
			"session_expired",
			"Investigator authorization expired before the save.",
		)

	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):
		writeHuntError(
			w, http.StatusRequestTimeout,
			"request_cancelled",
			"The operation was cancelled before persistence.",
		)

	case errors.Is(err, hunt.ErrRevisionConflict):

		writeHuntError(
			w, http.StatusConflict,
			"revision_conflict",
			"Hunt has changed. Reload before editing.",
		)

	case errors.Is(err, hunt.ErrHuntExists):

		writeHuntError(
			w, http.StatusConflict,
			"hunt_exists",
			"Hunt identifier already exists",
		)

	case errors.Is(err, hunt.ErrHuntTooLarge):

		writeHuntError(
			w, http.StatusRequestEntityTooLarge,
			"hunt_too_large",
			"Hunt exceeds supported storage size",
		)

	default:

		writeHuntError(
			w, http.StatusServiceUnavailable,
			"hunt_storage_unavailable",
			"Unable to complete hunt storage operation",
		)
	}
}

func registerHuntRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *hunt.Store,
	profileStore *profile.Store,
	expectedOrigin string,
) {
	protect := func(
		mutation bool,
		handler http.HandlerFunc,
	) http.Handler {
		guarded := http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if mutation {
					origins := r.Header.Values("Origin")

					if len(origins) != 1 ||
						origins[0] != expectedOrigin {
						writeHuntError(
							w, http.StatusForbidden,
							"forbidden_origin",
							"Invalid request origin",
						)
						return
					}
				}

				if store == nil {
					writeHuntError(
						w, http.StatusServiceUnavailable,
						"hunt_storage_unavailable",
						"Threat hunting storage is unavailable",
					)
					return
				}

				if profileStore == nil {
					writeHuntError(
						w, http.StatusServiceUnavailable,
						"profile_unavailable",
						"Investigator profile unavailable",
					)
					return
				}

				if _, err := profileStore.Load(); err != nil {
					if errors.Is(
						err, profile.ErrProfileNotFound,
					) {
						writeHuntError(
							w, http.StatusConflict,
							"profile_required",
							"Configure an investigator profile first",
						)
					} else {
						writeHuntError(
							w, http.StatusServiceUnavailable,
							"profile_unavailable",
							"Unable to load investigator profile",
						)
					}
					return
				}

				if mutation {
					token, valid := extractBearerToken(r)

					if !valid {
						writeHuntStoreError(
							w, incident.ErrEvidenceAccessExpired,
						)
						return
					}

					guard := hunt.EvidenceCommitGuard(
						func(commit func() error) error {
							return manager.commitEvidence(
								r.Context(), token, commit,
							)
						},
					)

					r = r.WithContext(context.WithValue(
						r.Context(), huntCommitGuardKey{}, guard,
					))
				}

				handler.ServeHTTP(w, r)
			},
		)

		return requirePassiveSession(manager, guarded)
	}

	registerHuntMutations(mux, store, protect)
	registerHuntReportRoutes(mux, manager, store, protect)
	registerHuntHistoryRoutes(mux, store, protect)
	registerHuntEvidenceRoutes(mux, manager, store, protect)

	mux.Handle(
		"GET /api/hunts",
		protect(false, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			records, err := store.List()

			if err != nil {
				writeHuntStoreError(w, err)
				return
			}

			catalog := make(
				[]huntCatalogEntry, 0, len(records),
			)

			for _, record := range records {
				catalog = append(catalog, huntCatalogEntry{
					ID:         record.ID,
					Title:      record.Metadata.Title,
					CaseNumber: record.Metadata.CaseNumber,
					Status:     record.Metadata.Status,
					Revision:   record.Revision,
					UpdatedAt:  record.UpdatedAt,
				})
			}

			writeHuntJSON(w, http.StatusOK, catalog)
		}),
	)

	mux.Handle(
		"GET /api/hunts/categories",
		protect(false, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			writeHuntJSON(
				w, http.StatusOK,
				hunt.DefaultCategories(),
			)
		}),
	)

	mux.Handle(
		"GET /api/hunts/{id}",
		protect(false, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			record, err := store.Get(r.PathValue("id"))

			if err != nil {
				writeHuntStoreError(w, err)
				return
			}

			writeHuntJSON(w, http.StatusOK, record)
		}),
	)

	mux.Handle(
		"POST /api/hunts",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var request huntCreateRequest

			if !decodeIncidentRequest(
				w, r, &request,
				"title",
				"case_number",
				"objective",
				"scope",
			) {
				return
			}

			investigator, err := profileStore.Load()

			if err != nil {
				writeHuntError(
					w, http.StatusServiceUnavailable,
					"profile_unavailable",
					"Unable to load investigator profile",
				)
				return
			}

			record, err := hunt.New(hunt.CreateInput{
				Title:        request.Title,
				CaseNumber:   request.CaseNumber,
				Objective:    request.Objective,
				Scope:        request.Scope,
				Investigator: investigator.FullName(),
			})

			if err != nil {
				writeHuntError(
					w, http.StatusBadRequest,
					"invalid_hunt",
					"Invalid threat hunt metadata",
				)
				return
			}

			if err := store.Create(record, huntCommitGuard(r)); err != nil {
				writeHuntStoreError(w, err)
				return
			}

			w.Header().Set(
				"Location", "/api/hunts/"+record.ID,
			)

			writeHuntJSON(
				w, http.StatusCreated, record,
			)
		}),
	)
}
