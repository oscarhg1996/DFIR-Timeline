package timeline

import (
	"strings"
	"testing"
)

func TestReferenceURLValidation(t *testing.T) {
	allowed := []string{
		"https://example.com/",
		"http://example.com/",
		"https://security.microsoft.com/incidents/12345",
		"https://example.com/path?q=event%20one",
		"https://example.com/path#event",
		"https://example.com:8443/path",
	}

	blocked := []string{
		"",
		"example.com",
		"//example.com",
		"/local/path",
		"javascript:alert(1)",
		"file:///C:/Windows",
		"data:text/html,example",
		"ftp://example.com",
		"ms-settings:",
		"mailto:user@example.com",
		"https://",
		"https:///path",
		"https://user:password@example.com",
		"https://example.com\\outside",
		"https://example.com/a b",
		"https://example.com/%0a",
		"https://example.com/%00",
		"https://example.com/%7f",
		"https://example.com/%ZZ",
		"https://example.com/\u202e",
		" https://example.com",
		"https://example.com ",
		"https://example.com/" + strings.Repeat("a", 2048),
	}

	for _, value := range allowed {
		if !ValidReferenceURL(value) {
			t.Errorf("valid URL rejected: %q", value)
		}
	}

	for _, value := range blocked {
		if ValidReferenceURL(value) {
			t.Errorf("invalid URL accepted: %q", value)
		}
	}
}

func TestReferenceCollectionValidation(t *testing.T) {
	valid := []Reference{
		{
			Label: "Investigation",
			URL:   "https://example.com/case/1",
		},
		{
			URL: "https://example.com/case/2",
		},
	}

	if err := ValidateReferences(valid); err != nil {
		t.Fatal(err)
	}

	duplicate := append(
		cloneReferences(valid),
		valid[0],
	)

	if ValidateReferences(duplicate) == nil {
		t.Fatal("duplicate URL accepted")
	}

	excessive := make(
		[]Reference, MaxReferencesPerEvent+1,
	)

	if ValidateReferences(excessive) == nil {
		t.Fatal("excessive reference count accepted")
	}

	invalidLabels := []string{
		" label",
		"label ",
		"line\nbreak",
		"hidden\u202e",
		strings.Repeat("a", MaxReferenceLabelLength+1),
	}

	for _, label := range invalidLabels {
		reference := Reference{
			Label: label,
			URL:   "https://example.com",
		}

		if reference.Validate() == nil {
			t.Errorf("invalid label accepted: %q", label)
		}
	}
}

func TestReferenceCloneIsolation(t *testing.T) {
	event := Event{
		References: []Reference{
			{
				Label: "Original",
				URL:   "https://example.com",
			},
		},
	}

	cloned := event.clone()

	if !event.Equal(cloned) {
		t.Fatal("cloned event differs")
	}

	cloned.References[0].Label = "Modified"

	if event.References[0].Label != "Original" {
		t.Fatal("clone changed original references")
	}

	if event.Equal(cloned) {
		t.Fatal("reference change not detected")
	}
}

func TestReferenceURLAuthorityHardening(t *testing.T) {
	blocked := []string{
		"https://example.com:99999/",
		"https://example.com:65536/",
		"https://example.com:0/",
		"https://example.com:/",
		"https://example.com:abc/",
		"https://example.com/%5c",
		"https://example.com/%5C",
		"https://%65xample.com/",
		"https://example.com%2foutside/",
	}

	for _, value := range blocked {
		if ValidReferenceURL(value) {
			t.Errorf("ambiguous URL accepted: %q", value)
		}
	}

	allowed := []string{
		"https://example.com:443/",
		"http://example.com:80/",
		"https://example.com:65535/",
		"https://example.com/path?q=event%20one",
		"https://192.168.1.10:8443/",
		"https://[::1]:8443/",
	}

	for _, value := range allowed {
		if !ValidReferenceURL(value) {
			t.Errorf("valid URL rejected: %q", value)
		}
	}
}
