package report

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/signintech/gopdf"
)

const (
	MaxReportPages = 500
	BodyBottom     = 730.0
)

type renderer struct {
	header string
	pdf    *gopdf.GoPdf
	ctx    context.Context
	page   int
	y      float64
}

func Render(ctx context.Context, report Report) ([]byte, error) {
	if err := report.checkLimits(); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	pdf := &gopdf.GoPdf{}

	pdf.Start(gopdf.Config{
		PageSize: gopdf.Rect{
			W: PageWidth,
			H: PageHeight,
		},
	})

	for _, font := range []struct {
		name string
		data []byte
	}{
		{"Regular", regularFont},
		{"Bold", boldFont},
	} {
		if err := pdf.AddTTFFontByReader(
			font.name,
			bytes.NewReader(font.data),
		); err != nil {
			return nil, fmt.Errorf("load embedded font: %w", err)
		}
	}

	r := &renderer{
		pdf: pdf,
		ctx: ctx,
	}

	if err := r.newPage(); err != nil {
		return nil, err
	}

	if err := r.renderReport(report); err != nil {
		return nil, err
	}

	if err := r.footer(); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	data, err := pdf.GetBytesPdfReturnErr()

	if err != nil {
		return nil, err
	}

	if len(data) > MaxPDFBytes {
		return nil, ErrPDFTooLarge
	}

	return data, nil
}

func (r *renderer) text(
	x, y float64,
	font string,
	size float64,
	text string,
) error {
	if err := r.pdf.SetFont(font, "", size); err != nil {
		return err
	}

	r.pdf.SetXY(x, y)

	return r.pdf.Text(text)
}

func (r *renderer) footer() error {
	r.pdf.SetStrokeColor(190, 198, 208)
	r.pdf.SetLineWidth(0.5)

	r.pdf.Line(
		PageMargin, 749,
		PageWidth-PageMargin, 749,
	)

	r.pdf.SetTextColor(90, 100, 110)

	return r.text(
		PageMargin, 765,
		"Regular", 9,
		fmt.Sprintf(
			"DFIR-Timeline | Sensitive investigation material | Page %d",
			r.page,
		),
	)
}

func (r *renderer) newPage() error {
	if err := r.ctx.Err(); err != nil {
		return err
	}

	if r.page >= MaxReportPages {
		return ErrReportTooLarge
	}

	if r.page > 0 {
		if err := r.footer(); err != nil {
			return err
		}
	}

	r.pdf.AddPage()
	r.page++

	r.pdf.SetTextColor(24, 52, 73)

	if err := r.text(
		PageMargin, 44,
		"Bold", 11,
		r.pageHeader(),
	); err != nil {
		return err
	}

	r.pdf.SetStrokeColor(24, 52, 73)
	r.pdf.SetLineWidth(0.8)

	r.pdf.Line(
		PageMargin, 57,
		PageWidth-PageMargin, 57,
	)

	r.y = 80

	return nil
}

func (r *renderer) ensureSpace(height float64) error {
	if r.y+height > BodyBottom {
		return r.newPage()
	}

	return r.ctx.Err()
}

func (r *renderer) paragraph(
	text string,
	font string,
	size float64,
	indent float64,
) error {
	if text == "" {
		return nil
	}

	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\t", "    ")

	width := PageWidth - 2*PageMargin - indent
	lineHeight := size * 1.45

	for _, paragraph := range strings.Split(text, "\n") {
		if err := r.ctx.Err(); err != nil {
			return err
		}

		if paragraph == "" {
			if err := r.ensureSpace(lineHeight); err != nil {
				return err
			}

			r.y += lineHeight
			continue
		}

		if err := r.pdf.SetFont(
			font, "", size,
		); err != nil {
			return err
		}

		lines, err := r.pdf.SplitTextWithWordWrap(
			paragraph, width,
		)

		if err != nil {
			return err
		}

		for _, line := range lines {
			if err := r.ensureSpace(lineHeight); err != nil {
				return err
			}

			r.pdf.SetTextColor(35, 45, 55)

			if err := r.text(
				PageMargin+indent,
				r.y,
				font, size, line,
			); err != nil {
				return err
			}

			r.y += lineHeight
		}
	}

	return nil
}

func eventColor(color string) [3]uint8 {
	switch color {
	case "blue":
		return [3]uint8{37, 99, 235}
	case "green":
		return [3]uint8{22, 163, 74}
	case "yellow":
		return [3]uint8{202, 138, 4}
	case "orange":
		return [3]uint8{234, 88, 12}
	case "red":
		return [3]uint8{220, 38, 38}
	case "purple":
		return [3]uint8{147, 51, 234}
	case "pink":
		return [3]uint8{219, 39, 119}
	default:
		return [3]uint8{100, 116, 139}
	}
}

func (r *renderer) renderReport(report Report) error {
	if err := r.paragraph(
		report.Metadata.Title,
		"Bold", 22, 0,
	); err != nil {
		return err
	}

	r.y += 8

	metadata := []string{
		"Case number: " + report.Metadata.CaseNumber,
		"Investigator: " + report.Metadata.Investigator,
		"Display timezone: " + report.Metadata.DisplayTimezone,
		fmt.Sprintf("Visible events: %d", len(report.Events)),
		"Generated: " + report.Metadata.GeneratedAt.UTC().
			Format("2006-01-02 15:04:05 UTC"),
	}

	for _, line := range metadata {
		if err := r.paragraph(
			line, "Regular", 10, 0,
		); err != nil {
			return err
		}
	}

	r.y += 18

	if len(report.Events) == 0 {
		return r.paragraph(
			"No presentation-visible events.",
			"Regular", 11, 0,
		)
	}

	lastDate := ""

	for _, event := range report.Events {
		if err := r.ensureSpace(105); err != nil {
			return err
		}

		if event.Date != lastDate {
			if err := r.paragraph(
				event.Date, "Bold", 14, 0,
			); err != nil {
				return err
			}

			r.y += 8
			lastDate = event.Date
		}

		color := eventColor(event.Color)

		r.pdf.SetStrokeColor(
			color[0], color[1], color[2],
		)

		r.pdf.SetLineWidth(4)

		r.pdf.Line(
			PageMargin+3, r.y-8,
			PageMargin+3, r.y+20,
		)

		if err := r.paragraph(
			event.Time, "Regular", 10, 15,
		); err != nil {
			return err
		}

		if err := r.paragraph(
			event.Title, "Bold", 13, 15,
		); err != nil {
			return err
		}

		r.y += 3

		if err := r.paragraph(
			event.Description, "Regular", 11, 15,
		); err != nil {
			return err
		}

		if event.Source != "" {
			if err := r.paragraph(
				"Source: "+event.Source,
				"Regular", 9, 15,
			); err != nil {
				return err
			}
		}

		if len(event.Tags) > 0 {
			if err := r.paragraph(
				"Tags: "+strings.Join(event.Tags, ", "),
				"Regular", 9, 15,
			); err != nil {
				return err
			}
		}

		for _, name := range event.Attachments {
			if err := r.paragraph(
				"Evidence: "+name,
				"Regular", 9, 15,
			); err != nil {
				return err
			}
		}

		for _, reference := range event.References {
			value := reference.URL

			if reference.Label != "" {
				value = reference.Label + " - " + value
			}

			if err := r.paragraph(
				"Reference: "+value,
				"Regular", 9, 15,
			); err != nil {
				return err
			}
		}

		r.y += 19
	}

	return nil
}

func (r *renderer) pageHeader() string {
	if r.header != "" {
		return r.header
	}

	return "DFIR-TIMELINE  /  INVESTIGATION TIMELINE"
}
