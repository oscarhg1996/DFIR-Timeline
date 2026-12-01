package server

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

const timelineAuditPageSize = 50

type timelineAuditResponse struct {
	IncidentID    string                `json:"incident_id"`
	RevisionExact string                `json:"revision_exact"`
	VersionToken  string                `json:"version_token"`
	Entries       []timeline.AuditEntry `json:"entries"`
	NextBefore    uint64                `json:"next_before"`
}

func registerTimelineAuditRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *incident.Store,
) {
	mux.Handle(
		"GET /api/incidents/{id}/timeline/audit",
		requirePassiveSession(
			manager,
			http.HandlerFunc(func(
				w http.ResponseWriter,
				r *http.Request,
			) {
				if store == nil {
					writeTimelineError(
						w, incident.ErrStorageUnavailable,
					)
					return
				}

				query, err := url.ParseQuery(r.URL.RawQuery)

				if err != nil {
					writeIncidentError(
						w, http.StatusBadRequest,
						"invalid_query",
						"Invalid audit query.",
					)
					return
				}

				for key, values := range query {
					if (key != "version" && key != "before") ||
						len(values) != 1 {
						writeIncidentError(
							w, http.StatusBadRequest,
							"invalid_query",
							"Invalid audit pagination query.",
						)
						return
					}
				}

				version := query.Get("version")

				if !timelineVersionPattern.MatchString(version) {
					writeIncidentError(
						w, http.StatusBadRequest,
						"invalid_version",
						"A valid timeline version is required.",
					)
					return
				}

				before := uint64(0)

				if query.Has("before") {
					before, err = strconv.ParseUint(
						query.Get("before"), 10, 64,
					)

					if err != nil ||
						before == 0 ||
						before > timeline.MaxAuditEntries ||
						strconv.FormatUint(before, 10) != query.Get("before") {
						writeIncidentError(
							w, http.StatusBadRequest,
							"invalid_cursor",
							"Invalid audit pagination cursor.",
						)
						return
					}
				}

				result, err := store.LoadTimelineByID(
					r.PathValue("id"),
				)

				if err != nil {
					writeTimelineError(w, err)
					return
				}

				if result.VersionToken != version {
					writeTimelineError(
						w, timeline.ErrTimelineConflict,
					)
					return
				}

				document := result.Document
				end := len(document.Audit)

				if before != 0 {
					if before > document.Revision {
						writeIncidentError(
							w, http.StatusBadRequest,
							"invalid_cursor",
							"Audit cursor exceeds timeline revision.",
						)
						return
					}

					end = int(before - 1)
				}

				start := end - timelineAuditPageSize

				if start < 0 {
					start = 0
				}

				entries := make(
					[]timeline.AuditEntry, 0, end-start,
				)

				for i := end - 1; i >= start; i-- {
					entries = append(entries, document.Audit[i])
				}

				next := uint64(0)

				if start > 0 {
					next = uint64(start + 1)
				}

				writeIncidentJSON(
					w, http.StatusOK,
					timelineAuditResponse{
						IncidentID: document.IncidentID,
						RevisionExact: strconv.FormatUint(
							document.Revision, 10,
						),
						VersionToken: result.VersionToken,
						Entries:      entries,
						NextBefore:   next,
					},
				)
			}),
		),
	)
}
