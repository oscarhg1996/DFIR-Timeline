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

// securityHeaders applies browser security policies.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			headers := w.Header()

			headers.Set("Content-Security-Policy",
				"default-src 'none'; "+
					"script-src 'self'; "+
					"style-src 'self'; "+
					"img-src 'self'; "+
					"font-src 'self'; "+
					"connect-src 'self'; "+
					"object-src 'none'; "+
					"base-uri 'none'; "+
					"frame-ancestors 'none'; "+
					"form-action 'self'")

			headers.Set("X-Frame-Options", "DENY")
			headers.Set("X-Content-Type-Options", "nosniff")
			headers.Set("Referrer-Policy", "no-referrer")
			headers.Set("Cache-Control", "no-store")
			headers.Set("Cross-Origin-Resource-Policy", "same-origin")

			headers.Set("Permissions-Policy",
				"camera=(), microphone=(), geolocation=(), "+
					"payment=(), usb=()")

			next.ServeHTTP(w, r)
		},
	)
}
