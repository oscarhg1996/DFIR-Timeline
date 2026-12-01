package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/incident"
	"github.com/oscarhg1996/DFIR-Timeline/internal/profile"
	"github.com/oscarhg1996/DFIR-Timeline/internal/report"
)

type pdfExportRequest struct {
	Confirm         bool   `json:"confirm"`
	IncidentVersion string `json:"incident_version"`
	TimelineVersion string `json:"timeline_version"`
}

func registerReportRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *incident.Store,
	profileStore *profile.Store,
	expectedOrigin string,
) {
	// Only one PDF generation operation at a time.
	gate := make(chan struct{}, 1)

	handler := http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			origins := r.Header.Values("Origin")

			if len(origins) != 1 ||
				origins[0] != expectedOrigin {
				writeIncidentError(
					w, http.StatusForbidden,
					"forbidden_origin",
					"Invalid request origin.",
				)
				return
			}

			if store == nil || profileStore == nil {
				writeTimelineError(
					w, incident.ErrStorageUnavailable,
				)
				return
			}

			identifier := r.PathValue("id")

			if !timelineIDPattern.MatchString(identifier) {
				writeIncidentError(
					w, http.StatusBadRequest,
					"invalid_identifier",
					"Invalid investigation identifier.",
				)
				return
			}

			var request pdfExportRequest

			if !decodeIncidentRequest(
				w, r, &request,
				"confirm",
				"incident_version",
				"timeline_version",
			) {
				return
			}

			if !request.Confirm {
				writeIncidentError(
					w, http.StatusBadRequest,
					"confirmation_required",
					"Explicit PDF export confirmation is required.",
				)
				return
			}

			if !timelineVersionPattern.MatchString(
				request.IncidentVersion,
			) || !timelineVersionPattern.MatchString(
				request.TimelineVersion,
			) {
				writeIncidentError(
					w, http.StatusBadRequest,
					"invalid_version",
					"Valid investigation and timeline versions are required.",
				)
				return
			}

			if _, err := profileStore.Load(); err != nil {
				writeIncidentError(
					w, http.StatusConflict,
					"profile_unavailable",
					"Investigator profile is unavailable.",
				)
				return
			}

			select {
			case gate <- struct{}{}:
				defer func() { <-gate }()
			default:
				writeIncidentError(
					w, http.StatusTooManyRequests,
					"export_busy",
					"Another PDF export is in progress.",
				)
				return
			}

			token, valid := extractBearerToken(r)

			if !valid || !manager.verifySession(token) {
				writeTimelineError(
					w, incident.ErrEvidenceAccessExpired,
				)
				return
			}

			ctx, cancel := context.WithTimeout(
				r.Context(), 30*time.Second,
			)

			defer cancel()

			controller := http.NewResponseController(w)

			if err := controller.SetWriteDeadline(
				time.Now().Add(45 * time.Second),
			); err != nil &&
				!errors.Is(err, http.ErrNotSupported) {
				writeIncidentError(
					w, http.StatusServiceUnavailable,
					"export_unavailable",
					"Unable to establish export response deadline.",
				)
				return
			}

			snapshot, err := store.LoadExportSnapshotByID(
				identifier,
			)

			if err != nil {
				writeTimelineError(w, err)
				return
			}

			if snapshot.Incident.VersionToken !=
				request.IncidentVersion ||
				snapshot.Timeline.VersionToken !=
					request.TimelineVersion {
				writeIncidentError(
					w, http.StatusConflict,
					"export_version_conflict",
					"Investigation changed. Refresh before exporting.",
				)
				return
			}

			record := snapshot.Incident.Record

			model, err := report.NewReport(
				report.Metadata{
					Title:      record.Metadata.Title,
					CaseNumber: record.Metadata.CaseNumber,
					Investigator: record.Metadata.Investigator.FirstName +
						" " +
						record.Metadata.Investigator.LastName,
					DisplayTimezone: record.Settings.DisplayTimezone,
					GeneratedAt:     time.Now().UTC(),
				},
				snapshot.Timeline.Document.Events,
			)

			if err != nil {
				writeReportError(w, err)
				return
			}

			data, err := report.Render(ctx, model)

			if err != nil {
				writeReportError(w, err)
				return
			}

			if err := ctx.Err(); err != nil {
				writeReportError(w, err)
				return
			}

			// Revalidate authorization after rendering,
			// before releasing the investigation data.
			if !manager.verifySession(token) {
				writeTimelineError(
					w, incident.ErrEvidenceAccessExpired,
				)
				return
			}

			filename := "DFIR-Timeline-" +
				identifier + ".pdf"

			w.Header().Set(
				"Content-Type", "application/pdf",
			)

			w.Header().Set(
				"Content-Disposition",
				`attachment; filename="`+filename+`"`,
			)

			w.Header().Set(
				"Content-Length",
				strconv.Itoa(len(data)),
			)

			w.Header().Set(
				"Cache-Control", "no-store",
			)

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		},
	)

	mux.Handle(
		"POST /api/incidents/{id}/timeline/export/pdf",
		requirePassiveSession(manager, handler),
	)
}

func writeReportError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, report.ErrReportTooLarge),
		errors.Is(err, report.ErrPDFTooLarge):

		writeIncidentError(
			w, http.StatusRequestEntityTooLarge,
			"export_too_large",
			"Timeline exceeds the PDF export limits.",
		)

	case errors.Is(err, report.ErrInvalidReport):

		writeIncidentError(
			w, http.StatusConflict,
			"invalid_report",
			"Saved investigation data cannot be exported.",
		)

	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):

		writeIncidentError(
			w, http.StatusRequestTimeout,
			"export_cancelled",
			"PDF export was cancelled or exceeded its deadline.",
		)

	default:
		writeIncidentError(
			w, http.StatusServiceUnavailable,
			"export_unavailable",
			"Unable to generate the PDF report.",
		)
	}
}
