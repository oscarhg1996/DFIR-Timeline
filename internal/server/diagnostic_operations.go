package server

import (
	"net/http"
	"strings"

	"github.com/oscarhg1996/DFIR-Timeline/internal/diagnostics"
)

type diagnosticResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *diagnosticResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *diagnosticResponseWriter) WriteHeader(status int) {
	if w.status == 0 && status >= 200 {
		w.status = status
	}

	w.ResponseWriter.WriteHeader(status)
}

func (w *diagnosticResponseWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}

	return w.ResponseWriter.Write(data)
}

func diagnosticEventForPath(path string) diagnostics.Event {
	if !strings.HasPrefix(path, "/api/incidents/") {
		return ""
	}

	if strings.HasSuffix(path, "/timeline/export/pdf") {
		return diagnostics.PDFExportFailed
	}

	for _, segment := range strings.Split(path, "/") {
		if segment == "evidence" {
			return diagnostics.EvidenceOperationFailed
		}
	}

	return ""
}

// Only predefined event codes are persisted.
// Paths, request bodies and response bodies are never recorded.
func diagnosticOperations(
	logger *diagnostics.Logger,
	next http.Handler,
) http.Handler {
	if logger == nil {
		return next
	}

	return http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		event := diagnosticEventForPath(r.URL.Path)

		if event == "" {
			next.ServeHTTP(w, r)
			return
		}

		response := &diagnosticResponseWriter{
			ResponseWriter: w,
		}

		next.ServeHTTP(response, r)

		if response.status >= 500 &&
			response.status <= 599 {
			_ = logger.Record(event)
		}
	})
}
