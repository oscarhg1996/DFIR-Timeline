package main

import "testing"

func TestApplicationBanner(t *testing.T) {
	expected := "DFIR-Timeline v0.1.0-dev"
	actual := applicationBanner()

	if actual != expected {
		t.Errorf(
			"applicationBanner() = %q; expected %q",
			actual,
			expected,
		)
	}
}
