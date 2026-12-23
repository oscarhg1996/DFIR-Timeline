package report

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/oscarhg1996/DFIR-Timeline/internal/hunt"
	"github.com/signintech/gopdf"
)

type HuntReportMode string

const (
	HuntReportExecutive HuntReportMode = "executive"
	HuntReportTechnical HuntReportMode = "technical"
)

type huntReportBlock struct {
	Text string
	Bold bool
	Size float64
}

func huntReportTimestamp(value *time.Time) string {
	if value == nil {
		return "Not recorded."
	}

	return value.UTC().Format(time.RFC3339Nano)
}

func huntReportLabel(value string) string {
	labels := map[string]string{
		"open":           "Open",
		"in_progress":    "In Progress",
		"on_hold":        "On Hold",
		"closed":         "Closed",
		"pending":        "Pending",
		"completed":      "Completed",
		"not_assessed":   "Not Assessed",
		"no_matches":     "No Matches",
		"benign":         "Benign",
		"suspicious":     "Suspicious",
		"malicious":      "Malicious",
		"inconclusive":   "Inconclusive",
		"visibility_gap": "Visibility Gap",
		"not_applicable": "Not Applicable",
	}

	if label, found := labels[value]; found {
		return label
	}

	return value
}

func buildHuntReport(
	record hunt.Hunt,
	mode HuntReportMode,
	generatedAt time.Time,
) ([]huntReportBlock, error) {
	if err := record.Validate(); err != nil {
		return nil, ErrInvalidReport
	}

	if generatedAt.IsZero() {
		return nil, ErrInvalidReport
	}

	if mode != HuntReportExecutive &&
		mode != HuntReportTechnical {
		return nil, ErrInvalidReport
	}

	blocks := make([]huntReportBlock, 0)

	heading := func(value string) {
		blocks = append(blocks, huntReportBlock{
			Text: value,
			Bold: true,
			Size: 15,
		})
	}

	subheading := func(value string) {
		blocks = append(blocks, huntReportBlock{
			Text: value,
			Bold: true,
			Size: 12,
		})
	}

	body := func(value string) {
		if strings.TrimSpace(value) == "" {
			value = "Not recorded."
		}

		blocks = append(blocks, huntReportBlock{
			Text: value,
			Size: 11,
		})
	}

	field := func(label, value string) {
		if strings.TrimSpace(value) == "" {
			value = "Not recorded."
		}

		body(label + ": " + value)
	}

	references := func(ids []string) {
		if len(ids) > 0 {
			field("Source references", strings.Join(ids, ", "))
		}
	}

	title := "Executive Threat Hunting Report"

	if mode == HuntReportTechnical {
		title = "Technical Threat Hunting Report"
	}

	blocks = append(blocks, huntReportBlock{
		Text: record.Metadata.Title,
		Bold: true,
		Size: 22,
	})

	heading(title)

	field("Case reference", record.Metadata.CaseNumber)
	field("Investigator", record.Metadata.Investigator)
	field("Hunt ID", record.ID)
	field("Hunt status", huntReportLabel(string(record.Metadata.Status)))
	field("Saved revision", fmt.Sprint(record.Revision))

	field(
		"Generated",
		generatedAt.UTC().Format(time.RFC3339),
	)

	heading("1. Investigation Overview")

	subheading("Hunting Objective")
	body(record.Metadata.Objective)

	subheading("Scope")
	body(record.Metadata.Scope)

	heading("2. Executive Summary")
	body(record.Assessment.ExecutiveSummary)

	intelligence := record.Intelligence

	heading("3. Threat Intelligence")
	body(intelligence.Summary)

	field(
		"Threat actors",
		strings.Join(intelligence.ThreatActors, ", "),
	)

	field(
		"Malware",
		strings.Join(intelligence.Malware, ", "),
	)

	field(
		"Vulnerabilities",
		strings.Join(intelligence.Vulnerabilities, ", "),
	)

	field("IOCs", fmt.Sprint(len(intelligence.IOCs)))
	field("IOAs", fmt.Sprint(len(intelligence.IOAs)))
	field("TTPs", fmt.Sprint(len(intelligence.TTPs)))

	heading("4. Hunting Coverage")

	statusCounts := make(map[hunt.ActivityStatus]int)
	dispositionCounts := make(map[hunt.Disposition]int)
	categoryCounts := make(map[string]int)

	categoryOrder := make([]string, 0)

	for _, activity := range record.Activities {
		statusCounts[activity.Status]++
		dispositionCounts[activity.Disposition]++

		if _, found := categoryCounts[activity.Category]; !found {
			categoryOrder = append(
				categoryOrder, activity.Category,
			)
		}

		categoryCounts[activity.Category]++
	}

	field("Total activities", fmt.Sprint(len(record.Activities)))

	for _, status := range []hunt.ActivityStatus{
		hunt.ActivityPending,
		hunt.ActivityInProgress,
		hunt.ActivityCompleted,
	} {
		field(
			huntReportLabel(string(status)),
			fmt.Sprint(statusCounts[status]),
		)
	}

	subheading("Activity Dispositions")

	for _, disposition := range []hunt.Disposition{
		hunt.DispositionNotAssessed,
		hunt.DispositionNoMatches,
		hunt.DispositionBenign,
		hunt.DispositionSuspicious,
		hunt.DispositionMalicious,
		hunt.DispositionInconclusive,
		hunt.DispositionVisibilityGap,
		hunt.DispositionNotApplicable,
	} {
		field(
			huntReportLabel(string(disposition)),
			fmt.Sprint(dispositionCounts[disposition]),
		)
	}

	subheading("Telemetry Categories")

	if len(categoryOrder) == 0 {
		body("No hunting activities recorded.")
	}

	for _, category := range categoryOrder {
		field(category, fmt.Sprint(categoryCounts[category]))
	}

	body(
		"No Matches applies only to the recorded search " +
			"and available telemetry. It does not establish " +
			"that the environment is uncompromised.",
	)

	heading("5. Investigation Activities")

	if len(record.Activities) == 0 {
		body("No hunting activities recorded.")
	}

	for _, category := range categoryOrder {
		subheading(category)

		for _, activity := range record.Activities {
			if activity.Category != category {
				continue
			}

			subheading(activity.Title)

			field("Platform", activity.Platform)
			field("Objective", activity.Description)

			field(
				"Status",
				huntReportLabel(string(activity.Status)),
			)

			field(
				"Disposition",
				huntReportLabel(string(activity.Disposition)),
			)

			field(
				"Search start (UTC)",
				huntReportTimestamp(activity.SearchStart),
			)

			field(
				"Search end (UTC)",
				huntReportTimestamp(activity.SearchEnd),
			)

			field(
				"Execution time (UTC)",
				huntReportTimestamp(activity.ExecutedAt),
			)

			resultCount := "Not recorded."

			if activity.ResultCount != nil {
				resultCount = fmt.Sprint(*activity.ResultCount)
			}

			field("Result count", resultCount)

			field("Findings", activity.Findings)
			field("Limitations", activity.Limitations)

			if mode == HuntReportTechnical {
				subheading("Supporting Evidence")

				if len(activity.Evidence) == 0 {
					body("No supporting evidence attached.")
				}

				for _, attachment := range activity.Evidence {
					field("Filename", attachment.OriginalName)
					field("Evidence ID", attachment.ID)
					field("Size (bytes)", fmt.Sprint(attachment.Size))
					field("SHA-256", attachment.SHA256)
					field(
						"Attached (UTC)",
						attachment.AttachedAt.UTC().Format(time.RFC3339Nano),
					)
				}

				field("Query language", activity.QueryLanguage)

				subheading("Hunting Query")
				body(activity.Query)
			}
		}
	}

	heading("6. Final Assessment")

	subheading("Conclusion")
	body(record.Assessment.Conclusion)

	subheading("Limitations")
	body(record.Assessment.Limitations)

	subheading("Recommendations")
	body(record.Assessment.Recommendations)

	if mode == HuntReportTechnical {
		heading("7. Technical Appendix")

		subheading("Indicators of Compromise")

		if len(intelligence.IOCs) == 0 {
			body("No indicators recorded.")
		}

		for _, indicator := range intelligence.IOCs {
			subheading(indicator.Type)

			field("Value", indicator.Value)
			field("Description", indicator.Description)
			references(indicator.SourceIDs)
		}

		subheading("Indicators of Attack")

		for _, behavior := range intelligence.IOAs {
			subheading(behavior.Name)
			body(behavior.Description)
			references(behavior.SourceIDs)
		}

		subheading("MITRE ATT&CK Techniques")

		for _, technique := range intelligence.TTPs {
			subheading(
				technique.TechniqueID + " - " + technique.Name,
			)

			body(technique.Description)
			references(technique.SourceIDs)
		}
	}

	heading("Recommended Mitigations")

	if len(intelligence.Mitigations) == 0 {
		body("No mitigations recorded.")
	}

	for _, mitigation := range intelligence.Mitigations {
		body(mitigation.Description)
		references(mitigation.SourceIDs)
	}

	heading("Intelligence Sources")

	if len(intelligence.Sources) == 0 {
		body("No external sources recorded.")
	}

	for _, source := range intelligence.Sources {
		subheading(source.Title)

		field("Reference", source.ID)
		field("Publisher", source.Publisher)
		field("Published", source.PublishedAt)
		field("URL", source.URL)
	}

	totalBytes := 0

	for _, block := range blocks {
		totalBytes += len(block.Text)

		if totalBytes > MaxReportTextBytes {
			return nil, ErrReportTooLarge
		}
	}

	return blocks, nil
}

func RenderHunt(
	ctx context.Context,
	record hunt.Hunt,
	mode HuntReportMode,
	generatedAt time.Time,
) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	blocks, err := buildHuntReport(
		record, mode, generatedAt,
	)

	if err != nil {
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
			font.name, bytes.NewReader(font.data),
		); err != nil {
			return nil, err
		}
	}

	r := &renderer{
		pdf:    pdf,
		ctx:    ctx,
		header: "DFIR-TIMELINE  /  THREAT HUNTING REPORT",
	}

	if err := r.newPage(); err != nil {
		return nil, err
	}

	for _, block := range blocks {
		font := "Regular"

		if block.Bold {
			font = "Bold"

			if err := r.ensureSpace(55); err != nil {
				return nil, err
			}

			r.y += 8
		}

		if err := r.paragraph(
			block.Text, font, block.Size, 0,
		); err != nil {
			return nil, err
		}

		r.y += 3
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
