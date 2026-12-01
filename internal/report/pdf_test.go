package report

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

func TestRenderPreviewMissingFont(t *testing.T) {
	data, err := RenderPreview(nil)

	if !errors.Is(err, ErrMissingFont) ||
		data != nil {
		t.Fatal("missing font was not rejected")
	}
}

func TestRenderPreviewInvalidFont(t *testing.T) {
	data, err := RenderPreview(
		[]byte("not a valid TrueType font"),
	)

	if err == nil || data != nil {
		t.Fatal("invalid font was not rejected")
	}
}

func TestRenderPreviewPDF(t *testing.T) {
	fontPath := os.Getenv("DFIR_TEST_FONT")

	if fontPath == "" {
		t.Skip("development font not configured")
	}

	font, err := os.ReadFile(fontPath)

	if err != nil {
		t.Fatal(err)
	}

	data, err := RenderPreview(font)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatal("PDF header missing")
	}

	if !bytes.HasSuffix(
		bytes.TrimSpace(data),
		[]byte("%%EOF"),
	) {
		t.Fatal("PDF end marker missing")
	}

	if len(data) == 0 || len(data) > MaxPDFBytes {
		t.Fatal("unexpected PDF size")
	}

	if output := os.Getenv("DFIR_TEST_PDF"); output != "" {
		if err := os.WriteFile(output, data, 0600); err != nil {
			t.Fatal(err)
		}

		t.Logf("Synthetic PDF created: %s", output)
	}
}
