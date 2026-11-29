package profile

import (
	"errors"
	"strings"
	"testing"
)

func TestNewInvestigator(t *testing.T) {
	cases := []struct {
		first string
		last  string
		full  string
	}{
		{"John", "Smith", "John Smith"},
		{"  Jane  ", "  Doe  ", "Jane Doe"},
		{"Jose", "Garcia-Lopez", "Jose Garcia-Lopez"},
		{"Anne Marie", "O'Connor", "Anne Marie O'Connor"},
		{"Jos\u00e9", "Garc\u00eda", "Jos\u00e9 Garc\u00eda"},
		{"\u674e", "\u738b", "\u674e \u738b"},
	}

	for _, tc := range cases {
		t.Run(tc.full, func(t *testing.T) {
			investigator, err := NewInvestigator(
				tc.first,
				tc.last,
			)

			if err != nil {
				t.Fatal(err)
			}

			if investigator.FullName() != tc.full {
				t.Error("unexpected investigator display name")
			}
		})
	}
}

func TestRejectInvalidInvestigator(t *testing.T) {
	cases := []string{
		"",
		"   ",
		"12345",
		"<script>",
		"John\nSmith",
		"John\x00Smith",
		"John\u202eSmith",
		"---",
		strings.Repeat("A", 101),
		string([]byte{0xff}),
	}

	for _, name := range cases {
		_, err := NewInvestigator(name, "Smith")

		if !errors.Is(err, ErrInvalidName) {
			t.Error("invalid first name accepted")
		}

		_, err = NewInvestigator("John", name)

		if !errors.Is(err, ErrInvalidName) {
			t.Error("invalid last name accepted")
		}
	}
}

func TestValidPIN(t *testing.T) {
	valid := []string{
		"0000",
		"0042",
		"1234",
		"123456",
		"123456789012",
	}

	for _, pin := range valid {
		if !ValidPIN(pin) {
			t.Error("valid PIN rejected")
		}
	}
}

func TestRejectInvalidPIN(t *testing.T) {
	invalid := []string{
		"",
		"123",
		"1234567890123",
		"abcd",
		"12a4",
		" 1234",
		"1234 ",
		"12.34",
		"-1234",
		"1234\n",
		"\u0661\u0662\u0663\u0664",
	}

	for _, pin := range invalid {
		if ValidPIN(pin) {
			t.Error("invalid PIN accepted")
		}
	}
}
