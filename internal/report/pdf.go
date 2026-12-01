package report

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/signintech/gopdf"
)

const (
	PageWidth  = 612.0
	PageHeight = 792.0
	PageMargin = 42.0

	MaxPDFBytes = 32 * 1024 * 1024
)

var (
	ErrMissingFont = errors.New("PDF font is missing")
	ErrPDFTooLarge = errors.New("PDF exceeds export size limit")
)

func RenderPreview(font []byte) ([]byte, error) {
	if len(font) == 0 {
		return nil, ErrMissingFont
	}

	pdf := gopdf.GoPdf{}

	pdf.Start(gopdf.Config{
		PageSize: gopdf.Rect{
			W: PageWidth,
			H: PageHeight,
		},
	})

	if err := pdf.AddTTFFontByReader(
		"Report", bytes.NewReader(font),
	); err != nil {
		return nil, fmt.Errorf("load PDF font: %w", err)
	}

	pdf.AddPage()

	if err := pdf.SetFont("Report", "", 20); err != nil {
		return nil, err
	}

	pdf.SetTextColor(24, 52, 73)
	pdf.SetXY(PageMargin, 65)

	if err := pdf.Text("DFIR-Timeline"); err != nil {
		return nil, err
	}

	pdf.SetStrokeColor(24, 52, 73)
	pdf.SetLineWidth(1)

	pdf.Line(
		PageMargin,
		82,
		PageWidth-PageMargin,
		82,
	)

	if err := pdf.SetFont("Report", "", 12); err != nil {
		return nil, err
	}

	pdf.SetTextColor(40, 40, 40)

	lines := []string{
		"PDF rendering foundation",
		"Synthetic investigation data only.",
		"Case: TEST-001",
		"Display timezone: UTC",
		"2026-12-01 10:00 UTC - Email received",
		"2026-12-01 10:15 UTC - Account disabled",
	}

	for i, line := range lines {
		pdf.SetXY(
			PageMargin,
			112+float64(i)*24,
		)

		if err := pdf.Text(line); err != nil {
			return nil, err
		}
	}

	data, err := pdf.GetBytesPdfReturnErr()

	if err != nil {
		return nil, fmt.Errorf("serialize PDF: %w", err)
	}

	if len(data) > MaxPDFBytes {
		return nil, ErrPDFTooLarge
	}

	return data, nil
}
