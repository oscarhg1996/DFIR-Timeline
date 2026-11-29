package server

import (
	"strings"
	"testing"
)

func TestTokensMatch(t *testing.T) {
	expected := strings.Repeat("A", 43)

	tests := []struct {
		name     string
		expected string
		supplied string
		match    bool
	}{
		{
			name:     "Matching tokens",
			expected: expected,
			supplied: expected,
			match:    true,
		},
		{
			name:     "First character mismatch",
			expected: expected,
			supplied: "B" + expected[1:],
			match:    false,
		},
		{
			name:     "Middle character mismatch",
			expected: expected,
			supplied: expected[:21] + "B" + expected[22:],
			match:    false,
		},
		{
			name:     "Last character mismatch",
			expected: expected,
			supplied: expected[:42] + "E",
			match:    false,
		},
		{
			name:     "Empty supplied token",
			expected: expected,
			supplied: "",
			match:    false,
		},
		{
			name:     "Empty expected token",
			expected: "",
			supplied: expected,
			match:    false,
		},
		{
			name:     "Both tokens empty",
			expected: "",
			supplied: "",
			match:    false,
		},
		{
			name:     "Truncated token",
			expected: expected,
			supplied: expected[:42],
			match:    false,
		},
		{
			name:     "Oversized token",
			expected: expected,
			supplied: expected + "A",
			match:    false,
		},
		{
			name:     "Matching invalid length tokens",
			expected: "invalid",
			supplied: "invalid",
			match:    false,
		},
		{
			name:     "Case mismatch",
			expected: expected,
			supplied: strings.ToLower(expected),
			match:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actual := tokensMatch(
				tc.expected,
				tc.supplied,
			)

			if actual != tc.match {
				t.Errorf(
					"tokensMatch returned %t; expected %t",
					actual,
					tc.match,
				)
			}
		})
	}
}

func TestGeneratedTokenComparison(t *testing.T) {
	first, err := generateToken()
	if err != nil {
		t.Fatal("token generation failed")
	}

	second, err := generateToken()
	if err != nil {
		t.Fatal("token generation failed")
	}

	if !tokensMatch(first, first) {
		t.Error("generated token did not match itself")
	}

	if tokensMatch(first, second) {
		t.Error("independently generated tokens matched")
	}
}
