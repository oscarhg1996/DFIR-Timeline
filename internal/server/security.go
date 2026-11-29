package server

import "net/http"

// validateHost rejects requests addressed to an unexpected host.
func validateHost(
	expectedHost string,
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Host != expectedHost {
				http.Error(
					w,
					"Forbidden",
					http.StatusForbidden,
				)
				return
			}

			next.ServeHTTP(w, r)
		},
	)
}
