package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
)

const (
	tokenSize          = 32
	encodedTokenLength = 43
)

// generateToken creates a cryptographically secure,
// URL-safe token containing 256 bits of randomness.
func generateToken() (string, error) {
	randomBytes := make([]byte, tokenSize)

	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(randomBytes), nil
}

// tokensMatch securely compares two fixed-length tokens.
func tokensMatch(expected, supplied string) bool {
	if len(expected) != encodedTokenLength ||
		len(supplied) != encodedTokenLength {
		return false
	}

	return subtle.ConstantTimeCompare(
		[]byte(expected),
		[]byte(supplied),
	) == 1
}
