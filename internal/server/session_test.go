package server

import (
	"encoding/base64"
	"regexp"
	"testing"
)

func TestGenerateToken(t *testing.T) {
	token, err := generateToken()

	if err != nil {
		t.Fatal("token generation failed")
	}

	if len(token) != 43 {
		t.Errorf(
			"token length = %d; expected 43",
			len(token),
		)
	}

	decoded, err := base64.RawURLEncoding.DecodeString(token)

	if err != nil {
		t.Fatal("token is not valid URL-safe base64")
	}

	if len(decoded) != 32 {
		t.Errorf(
			"decoded token length = %d; expected 32",
			len(decoded),
		)
	}
}

func TestTokenURLSafety(t *testing.T) {
	token, err := generateToken()

	if err != nil {
		t.Fatal("token generation failed")
	}

	pattern := regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

	if !pattern.MatchString(token) {
		t.Error("token contains unexpected characters")
	}
}

func TestTokenUniqueness(t *testing.T) {
	const iterations = 10000

	seen := make(map[string]struct{}, iterations)

	for i := 0; i < iterations; i++ {
		token, err := generateToken()

		if err != nil {
			t.Fatal("token generation failed")
		}

		if _, exists := seen[token]; exists {
			t.Fatal("duplicate token detected")
		}

		seen[token] = struct{}{}
	}
}
