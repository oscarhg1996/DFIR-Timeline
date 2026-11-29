package strictjson

import (
	"strings"
	"testing"
)

func TestValidateJSON(t *testing.T) {
	cases := []string{
		`{}`,
		`[]`,
		`{"name":"John"}`,
		`{"first":{"name":"John"},"last":{"name":"Smith"}}`,
		`{"items":[1,2,3]}`,
		`{"active":true,"value":null}`,
		`{"items":[{"name":"John"},{"name":"Jane"}]}`,
	}

	for _, data := range cases {
		if err := Validate([]byte(data)); err != nil {
			t.Error("valid JSON rejected")
		}
	}
}

func TestRejectAmbiguousJSON(t *testing.T) {
	cases := []string{
		"",
		"{",
		"[",
		`{"name":"John","name":"Jane"}`,
		`{"name":"John","NAME":"Jane"}`,
		`{"name":"John","\u006eame":"Jane"}`,
		`{"nested":{"pin":"1234","pin":"5678"}}`,
		`[{"name":"John","name":"Jane"}]`,
		`{} {}`,
		`{} true`,
		`{"name":}`,
		`{"name":"John",}`,
		strings.Repeat("[", 100) +
			"0" +
			strings.Repeat("]", 100),
		string([]byte{0xff}),
	}

	for index, data := range cases {
		if err := Validate([]byte(data)); err == nil {
			t.Errorf(
				"invalid JSON case %d accepted",
				index,
			)
		}
	}
}
