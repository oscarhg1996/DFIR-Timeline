package server

import (
	"net/http"
	"strings"
)

// extractBearerToken retrieves a single Bearer credential
// from the Authorization header.
func extractBearerToken(r *http.Request) (string, bool) {
	values := r.Header.Values("Authorization")

	if len(values) != 1 {
		return "", false
	}

	scheme, token, found := strings.Cut(values[0], " ")

	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}

	if len(token) != encodedTokenLength {
		return "", false
	}

	for _, char := range token {
		valid := (char >= 'A' && char <= 'Z') ||
			(char >= 'a' && char <= 'z') ||
			(char >= '0' && char <= '9') ||
			char == '-' ||
			char == '_'

		if !valid {
			return "", false
		}
	}

	return token, true
}

// requireSession prevents unauthorized requests from
// reaching protected application handlers.
func requireSession(
	manager *sessionManager,
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			token, valid := extractBearerToken(r)

			if !valid || !manager.validateSession(token) {
				w.Header().Set(
					"WWW-Authenticate",
					`Bearer realm="DFIR-Timeline"`,
				)

				http.Error(
					w,
					"Unauthorized",
					http.StatusUnauthorized,
				)

				return
			}

			next.ServeHTTP(w, r)
		},
	)
}
