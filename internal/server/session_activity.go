package server

import (
	"errors"
	"io"
	"net/http"
)

// sessionActivityHandler accepts authenticated,
// same-origin activity notifications with no request body.
func sessionActivityHandler(
	manager *sessionManager,
	expectedOrigin string,
) http.HandlerFunc {
	authorized := requireSession(
		manager,
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			},
		),
	)

	return func(w http.ResponseWriter, r *http.Request) {
		origins := r.Header.Values("Origin")

		if len(origins) != 1 || origins[0] != expectedOrigin {
			http.Error(
				w,
				"Forbidden",
				http.StatusForbidden,
			)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 1)

		body, err := io.ReadAll(r.Body)

		if err != nil {
			var sizeError *http.MaxBytesError

			if errors.As(err, &sizeError) {
				http.Error(
					w,
					"Request Entity Too Large",
					http.StatusRequestEntityTooLarge,
				)
				return
			}

			http.Error(
				w,
				"Bad Request",
				http.StatusBadRequest,
			)
			return
		}

		if len(body) != 0 {
			http.Error(
				w,
				"Bad Request",
				http.StatusBadRequest,
			)
			return
		}

		authorized.ServeHTTP(w, r)
	}
}
