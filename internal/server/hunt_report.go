package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
	"github.com/oscarhg1996/DFIR-Timeline/internal/report"
)

type huntPDFExportInput struct {
	Confirm bool                  `json:"confirm"`
	Mode    report.HuntReportMode `json:"mode"`
}

var huntPDFGate = make(chan struct{}, 1)

func registerHuntReportRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	store *hunt.Store,
	protect func(bool, http.HandlerFunc) http.Handler,
) {
	mux.Handle(
		"POST /api/hunts/{id}/export/pdf",
		protect(true, func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			var input huntPDFExportInput

			revision, ok := decodeHuntMutation(
				w, r, "export", &input,
			)

			if !ok {
				return
			}

			if !input.Confirm {
				writeHuntError(
					w, http.StatusBadRequest,
					"confirmation_required",
					"Explicit PDF export confirmation is required.",
				)
				return
			}

			if input.Mode != report.HuntReportExecutive &&
				input.Mode != report.HuntReportTechnical {
				invalidHuntRequest(w)
				return
			}

			select {
			case huntPDFGate <- struct{}{}:
				defer func() { <-huntPDFGate }()
			default:
				writeHuntError(
					w, http.StatusTooManyRequests,
					"export_busy",
					"Another hunt PDF export is in progress.",
				)
				return
			}

			token, valid := extractBearerToken(r)

			if !valid || !manager.verifySession(token) {
				writeHuntError(
					w, http.StatusUnauthorized,
					"session_expired",
					"Authentication is required.",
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
				writeHuntError(
					w, http.StatusServiceUnavailable,
					"export_unavailable",
					"Unable to establish export deadline.",
				)
				return
			}

			record, ok := loadHuntForMutation(
				w, store,
				r.PathValue("id"), revision,
			)

			if !ok {
				return
			}

			data, err := report.RenderHunt(
				ctx, record,
				input.Mode,
				time.Now().UTC(),
			)

			if err != nil {
				writeHuntReportError(w, err)
				return
			}

			if err := ctx.Err(); err != nil {
				writeHuntReportError(w, err)
				return
			}

			if !manager.verifySession(token) {
				writeHuntError(
					w, http.StatusUnauthorized,
					"session_expired",
					"Authentication expired during export.",
				)
				return
			}

			filename := "DFIR-Timeline-Hunt-" +
				record.ID + "-" +
				string(input.Mode) + ".pdf"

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

			w.Header().Set("Cache-Control", "no-store")

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		}),
	)
}

func writeHuntReportError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, report.ErrReportTooLarge),
		errors.Is(err, report.ErrPDFTooLarge):

		writeHuntError(
			w, http.StatusRequestEntityTooLarge,
			"export_too_large",
			"Hunt exceeds PDF export limits.",
		)

	case errors.Is(err, report.ErrInvalidReport):

		writeHuntError(
			w, http.StatusConflict,
			"invalid_report",
			"Saved hunt data cannot be exported.",
		)

	case errors.Is(err, context.Canceled),
		errors.Is(err, context.DeadlineExceeded):

		writeHuntError(
			w, http.StatusRequestTimeout,
			"export_cancelled",
			"PDF export was cancelled or exceeded its deadline.",
		)

	default:

		writeHuntError(
			w, http.StatusServiceUnavailable,
			"export_unavailable",
			"Unable to generate hunt PDF.",
		)
	}
}
