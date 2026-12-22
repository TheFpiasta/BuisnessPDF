package pdfType

import (
	"SimpleInvoice/config"
	"fmt"
	"math"
	"testing"

	"github.com/rs/zerolog"
)

// baselineOf returns the baseline of the first text that is exactly text.
func baselineOf(t *testing.T, texts []shownText, text string) float64 {
	t.Helper()

	for _, shown := range texts {
		if shown.text == text {
			return shown.baseline
		}
	}
	t.Fatalf("found no text %q in %+v", text, texts)

	return 0
}

func TestContentTextSize_setsTheSizeAndLineGapOfTheLetterText(t *testing.T) {
	t.Chdir("..") // the font files live in the repository root
	withClosingText := func(path string, field string) func(t *testing.T) string {
		return func(t *testing.T) string {
			return exampleRequest(t, path, func(body map[string]any) {
				// the invoice example spells its key "InvoiceBody"
				for _, texts := range []string{"InvoiceBody", "deliveryNodeTexts"} {
					if part, ok := body[texts].(map[string]any); ok {
						part[field] = "Zeile eins\nZeile zwei"
					}
				}
			})
		}
	}
	table := func(t *testing.T) string {
		return `{"headline":"Anhang","tableInfo":"Info","tableHeader":["Kopf"],"tableData":[["Zeile eins"],["Zeile zwei"]],"columnPercentages":[100],"pageNumberPrefix":"Seite"}`
	}
	logger := zerolog.Nop()

	documents := []struct {
		name     string
		document func() PdfType
		request  func(t *testing.T) string
		// lineStep returns the distance of the two lines for a content text size and its line gap
		lineStep func(size, gap float64) float64
	}{
		{name: "invoice closing text", document: func() PdfType { return NewInvoice(&logger) }, request: withClosingText("pdfType/pdfInvoiceExample.json", "closingText"),
			lineStep: func(size, gap float64) float64 { return size*mmPerPt + gap }},
		{name: "delivery note closing text", document: func() PdfType { return NewDeliveryNode(&logger) }, request: withClosingText("pdfType/pdfDeliveryNoteExample.json", "closingText"),
			lineStep: func(size, gap float64) float64 { return size*mmPerPt + gap }},
		// a table row has the line gap above and below its text
		{name: "table attachment rows", document: func() PdfType { return NewTableAttachment(&logger) }, request: table,
			lineStep: func(size, gap float64) float64 { return size*mmPerPt + 2*gap }},
	}

	// the DIN 5008 content text sizes with their line gaps
	for _, style := range []struct{ size, gap float64 }{{size: 10, gap: 3}, {size: 12, gap: 3.6}} {
		for _, d := range documents {
			t.Run(fmt.Sprintf("%s at %g pt", d.name, style.size), func(t *testing.T) {
				previous := config.Pdf.ContentTextSize
				config.Pdf.ContentTextSize = style.size
				t.Cleanup(func() { config.Pdf.ContentTextSize = previous })

				texts := renderedTexts(t, d.document(), d.request(t))

				step := baselineOf(t, texts, "Zeile zwei") - baselineOf(t, texts, "Zeile eins")
				if want := d.lineStep(style.size, style.gap); math.Abs(step-want) > 0.01 {
					t.Errorf("the two lines are %.2f mm apart, want %.2f", step, want)
				}
			})
		}
	}
}
