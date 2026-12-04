package server

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/diagnostics"
)

type diagnosticExportRequest struct {
	Confirm bool `json:"confirm"`
}

func registerDiagnosticRoutes(
	mux *http.ServeMux,
	manager *sessionManager,
	logger *diagnostics.Logger,
	expectedOrigin string,
) {
	gate := make(chan struct{}, 1)

	handler := http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			origins := r.Header.Values("Origin")

			if len(origins) != 1 ||
				origins[0] != expectedOrigin {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}

			var request diagnosticExportRequest

			r.Body = http.MaxBytesReader(w, r.Body, 1024)

			if !decodeIncidentRequest(
				w, r, &request, "confirm",
			) {
				return
			}

			if !request.Confirm {
				http.Error(
					w, "Confirmation required",
					http.StatusBadRequest,
				)
				return
			}

			if logger == nil {
				http.Error(
					w, "Diagnostics unavailable",
					http.StatusServiceUnavailable,
				)
				return
			}

			select {
			case gate <- struct{}{}:
				defer func() { <-gate }()
			default:
				http.Error(
					w, "Export busy",
					http.StatusTooManyRequests,
				)
				return
			}

			token, valid := extractBearerToken(r)

			if !valid || !manager.verifySession(token) {
				http.Error(
					w, "Unauthorized",
					http.StatusUnauthorized,
				)
				return
			}

			ctx, cancel := context.WithTimeout(
				r.Context(), 8*time.Second,
			)
			defer cancel()

			data, err := logger.Export(ctx)

			if err != nil || ctx.Err() != nil {
				_ = logger.Record(diagnostics.DiagnosticExportFailed)
				http.Error(
					w, "Diagnostic export unavailable",
					http.StatusServiceUnavailable,
				)
				return
			}

			if !manager.verifySession(token) {
				http.Error(
					w, "Unauthorized",
					http.StatusUnauthorized,
				)
				return
			}

			w.Header().Set(
				"Content-Type", "application/zip",
			)

			w.Header().Set(
				"Content-Disposition",
				`attachment; filename="DFIR-Timeline-Diagnostics.zip"`,
			)

			w.Header().Set(
				"Content-Length", strconv.Itoa(len(data)),
			)

			w.Header().Set("Cache-Control", "no-store")

			w.WriteHeader(http.StatusOK)

			if _, err := w.Write(data); err == nil {
				_ = logger.Record(diagnostics.DiagnosticExported)
			}
		},
	)

	mux.Handle(
		"POST /api/diagnostics/export",
		requirePassiveSession(manager, handler),
	)
}
