package incident

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/oscarhg1996/DFIR-Timeline/internal/timeline"
)

func TestLegacyTimelineCanonicalRoundTrip(t *testing.T) {
	f := newTimelineFixture(t)

	input := syntheticEvent(
		"Legacy synthetic event", "10:00", "UTC",
	)

	added := f.add(t, f.load(t), input)

	// Default-color events must omit the new field.
	original, err := timeline.Encode(added.Document)

	if err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(
		original, []byte(`"presentation_color"`),
	) {
		t.Fatal("default color changed legacy representation")
	}

	digest := sha256.Sum256(original)
	expectedVersion := hex.EncodeToString(digest[:])

	decoded, err := timeline.Decode(
		bytes.NewReader(original),
	)

	if err != nil {
		t.Fatal(err)
	}

	encoded, err := timeline.Encode(decoded)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(original, encoded) {
		t.Fatal("canonical representation changed")
	}

	version, err := timeline.Version(decoded)

	if err != nil {
		t.Fatal(err)
	}

	if version != expectedVersion ||
		version != added.VersionToken {
		t.Fatal("legacy-compatible version changed")
	}

	if decoded.Events[0].PresentationColor != "" {
		t.Fatal("unexpected default color")
	}

	if decoded.Audit[0].After == nil ||
		decoded.Audit[0].After.PresentationColor != "" {
		t.Fatal("legacy-compatible audit state changed")
	}
}
