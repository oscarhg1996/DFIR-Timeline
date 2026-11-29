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
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		},
	)
}

// validateOrigin rejects requests containing an unexpected Origin header.
func validateOrigin(
	expectedOrigin string,
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			origins := r.Header.Values("Origin")

			if len(origins) > 0 {
				if len(origins) != 1 || origins[0] != expectedOrigin {
					http.Error(w, "Forbidden", http.StatusForbidden)
					return
				}
			}

			next.ServeHTTP(w, r)
		},
	)
}
