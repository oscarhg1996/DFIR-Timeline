package browser

import (
	"errors"
	"reflect"
	"testing"
)

func TestValidateURL(t *testing.T) {
	tests := []struct {
		name   string
		target string
		valid  bool
	}{
		{"Valid loopback URL", "http://127.0.0.1:12345/", true},
		{"Minimum port", "http://127.0.0.1:1/", true},
		{"Maximum port", "http://127.0.0.1:65535/", true},
		{"Empty URL", "", false},
		{"Missing port", "http://127.0.0.1/", false},
		{"Zero port", "http://127.0.0.1:0/", false},
		{"Invalid port", "http://127.0.0.1:65536/", false},
		{"Negative port", "http://127.0.0.1:-1/", false},
		{"Non-numeric port", "http://127.0.0.1:abc/", false},
		{"External domain", "http://example.com:12345/", false},
		{"External IP", "http://192.168.1.10:12345/", false},
		{"Localhost alias", "http://localhost:12345/", false},
		{"IPv6 loopback", "http://[::1]:12345/", false},
		{"Wildcard address", "http://0.0.0.0:12345/", false},
		{"Deceptive hostname", "http://127.0.0.1.example.com:12345/", false},
		{"HTTPS scheme", "https://127.0.0.1:12345/", false},
		{"File scheme", "file:///C:/Windows/System32/", false},
		{"JavaScript scheme", "javascript:alert(1)", false},
		{"Data scheme", "data:text/html,test", false},
		{"FTP scheme", "ftp://127.0.0.1:12345/", false},
		{"User information", "http://user@127.0.0.1:12345/", false},
		{"Embedded password", "http://user:password@127.0.0.1:12345/", false},
		{"Query parameter", "http://127.0.0.1:12345/?test=1", false},
		{"Empty query", "http://127.0.0.1:12345/?", false},
		{"URL fragment", "http://127.0.0.1:12345/#test", false},
		{"Unexpected path", "http://127.0.0.1:12345/api/session/status", false},
		{"Directory traversal", "http://127.0.0.1:12345/../", false},
		{"Missing root path", "http://127.0.0.1:12345", false},
		{"Control character", "http://127.0.0.1:12345/\n", false},
		{"Shell metacharacters", "http://127.0.0.1:12345/;whoami", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateURL(tc.target)

			if tc.valid {
				if err != nil {
					t.Error("valid application URL rejected")
				}
				return
			}

			if !errors.Is(err, errInvalidURL) {
				t.Error("invalid application URL was not rejected")
			}
		})
	}
}

func TestBrowserCommand(t *testing.T) {
	const target = "http://127.0.0.1:12345/"

	tests := []struct {
		platform string
		command  string
		args     []string
	}{

		{
			platform: "darwin",
			command:  "/usr/bin/open",
			args:     []string{target},
		},
		{
			platform: "linux",
			command:  "/usr/bin/xdg-open",
			args:     []string{target},
		},
	}

	for _, tc := range tests {
		t.Run(tc.platform, func(t *testing.T) {
			name, args, err := browserCommand(
				tc.platform,
				target,
			)

			if err != nil {
				t.Fatal("browser command creation failed")
			}

			if name != tc.command {
				t.Error("unexpected launcher executable")
			}

			if !reflect.DeepEqual(args, tc.args) {
				t.Error("unexpected launcher arguments")
			}
		})
	}
}

func TestUnsupportedBrowserPlatform(t *testing.T) {
	name, args, err := browserCommand(
		"unsupported",
		"http://127.0.0.1:12345/",
	)

	if !errors.Is(err, errUnsupportedPlatform) {
		t.Error("unsupported platform was not rejected")
	}

	if name != "" || args != nil {
		t.Error("unsupported platform returned a command")
	}
}

func TestBrowserCommandRejectsInvalidURL(t *testing.T) {
	platforms := []string{
		"windows",
		"darwin",
		"linux",
	}

	for _, platform := range platforms {
		t.Run(platform, func(t *testing.T) {
			name, args, err := browserCommand(
				platform,
				"https://attacker.example/",
			)

			if !errors.Is(err, errInvalidURL) {
				t.Error("invalid URL was not rejected")
			}

			if name != "" || args != nil {
				t.Error("invalid URL produced a launcher command")
			}
		})
	}
}

func TestOpenRejectsInvalidURL(t *testing.T) {
	err := Open("https://attacker.example/")

	if !errors.Is(err, errInvalidURL) {
		t.Error("Open did not reject an invalid URL")
	}
}

func TestNonCanonicalURLRejection(t *testing.T) {
	tests := []struct {
		name   string
		target string
	}{
		{
			"Leading zero in port",
			"http://127.0.0.1:012345/",
		},
		{
			"Empty fragment",
			"http://127.0.0.1:12345/#",
		},
		{
			"Encoded root path",
			"http://127.0.0.1:12345/%2F",
		},
		{
			"Encoded traversal",
			"http://127.0.0.1:12345/%2e%2e/",
		},
		{
			"Double slash",
			"http://127.0.0.1:12345//",
		},
		{
			"Uppercase scheme",
			"HTTP://127.0.0.1:12345/",
		},
		{
			"Leading whitespace",
			" http://127.0.0.1:12345/",
		},
		{
			"Trailing whitespace",
			"http://127.0.0.1:12345/ ",
		},
		{
			"Alternative numeric IP",
			"http://2130706433:12345/",
		},
		{
			"Shortened loopback address",
			"http://127.1:12345/",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !errors.Is(
				validateURL(tc.target),
				errInvalidURL,
			) {
				t.Error("noncanonical URL was not rejected")
			}
		})
	}
}

func TestWindowsExternalCommandDisabled(t *testing.T) {
	name, args, err := browserCommand(
		"windows",
		"http://127.0.0.1:12345/",
	)

	if !errors.Is(err, errUnsupportedPlatform) {
		t.Error("legacy Windows command path remains available")
	}

	if name != "" || args != nil {
		t.Error("Windows returned an external launcher command")
	}
}
