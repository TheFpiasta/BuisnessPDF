package pdfType

import (
	din5008a "SimpleInvoice/norms/letter/din-5008-a"
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

// footerLineStep is the distance of two footer lines: a 10 pt line plus the footer's line gap.
const footerLineStep = 10*mmPerPt + din5008a.FontGabReceiver8

// footerColumn is the width of a footer column: three columns share the 165 mm body, 5 mm apart.
const footerColumn = (165 - 2*5) / 3.

// exampleRequest returns the example request body of path with the logo removed and change applied.
func exampleRequest(t *testing.T, path string, change func(body map[string]any)) string {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	body["senderInfo"].(map[string]any)["mimeLogoUrl"] = ""
	change(body)

	var encoded bytes.Buffer
	if err := json.NewEncoder(&encoded).Encode(body); err != nil {
		t.Fatalf("encode request body: %v", err)
	}
	return encoded.String()
}

func TestFooter_growsUpwardsForWrappedLinesInsteadOfOverlappingItsBottomLine(t *testing.T) {
	invoiceExample := exampleRequest(t, "pdfInvoiceExample.json", func(map[string]any) {})
	deliveryExample := exampleRequest(t, "pdfDeliveryNoteExample.json", func(map[string]any) {})
	// a word wider than half a footer column and at most a whole one: a value of n such words takes n footer lines
	const longWord = "Steuerberatungskanzlei"
	withLongSenderInfo := func(path string, field string, words int) string {
		return exampleRequest(t, path, func(body map[string]any) {
			body["senderInfo"].(map[string]any)[field] = strings.TrimSpace(strings.Repeat(longWord+" ", words))
		})
	}
	// render generates and writes the document of request; the PDF library prints the footer of the last page while writing
	render := func(t *testing.T, document PdfType, request string) {
		t.Helper()
		if err := document.SetDataFromRequest(httptest.NewRequest("POST", "/", strings.NewReader(request))); err != nil {
			t.Fatalf("read request: %v", err)
		}
		pdf, err := document.GeneratePDF()
		if err != nil {
			t.Fatalf("GeneratePDF() error = %v", err)
		}
		if err := pdf.Output(io.Discard); err != nil {
			t.Fatalf("write PDF: %v", err)
		}
	}
	invoiceFooterStart := func(t *testing.T, request string) float64 {
		t.Helper()
		logger := zerolog.Nop()
		invoice := NewInvoice(&logger)
		render(t, invoice, request)
		return invoice.footerStartY
	}
	deliveryFooterStart := func(t *testing.T, request string) float64 {
		t.Helper()
		logger := zerolog.Nop()
		deliveryNote := NewDeliveryNode(&logger)
		render(t, deliveryNote, request)
		return deliveryNote.footerStartY
	}

	tests := []struct {
		name          string
		footerStart   func(t *testing.T, request string) float64
		example       string
		longRequest   string
		wantMoreLines int // the footer lines added above the example's footer
	}{
		// the invoice footer has 4 lines, the middle column fills them; a 2-line tax number needs a fifth
		{name: "invoice, tax number of the middle column takes 2 lines", footerStart: invoiceFooterStart, example: invoiceExample, longRequest: withLongSenderInfo("pdfInvoiceExample.json", "taxNumber", 2), wantMoreLines: 1},
		// the left column has 3 values in the 4 lines, so one value of 2 lines still fits
		{name: "invoice, web of the left column takes 2 lines", footerStart: invoiceFooterStart, example: invoiceExample, longRequest: withLongSenderInfo("pdfInvoiceExample.json", "web", 2), wantMoreLines: 0},
		// the delivery note footer has 3 lines with its values from the second on, so a value may take 2 lines
		{name: "delivery note, web takes 2 lines", footerStart: deliveryFooterStart, example: deliveryExample, longRequest: withLongSenderInfo("pdfDeliveryNoteExample.json", "web", 2), wantMoreLines: 0},
		{name: "delivery note, web takes 3 lines", footerStart: deliveryFooterStart, example: deliveryExample, longRequest: withLongSenderInfo("pdfDeliveryNoteExample.json", "web", 3), wantMoreLines: 1},
	}
	t.Chdir("..") // the font files live in the repository root

	if width := widthOf(openSansMeasure(t), longWord, din5008a.FontSize10, ""); width <= footerColumn/2 || width > footerColumn {
		t.Fatalf("the long word is %.2f mm wide at 10 pt, want more than half and at most a %.2f mm footer column", width, footerColumn)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exampleStart := tt.footerStart(t, tt.example)

			got := tt.footerStart(t, tt.longRequest)

			if want := exampleStart - float64(tt.wantMoreLines)*footerLineStep; math.Abs(got-want) > 1e-9 {
				t.Errorf("footer starts at y %.2f, want %.2f (%d line(s) above the example's %.2f)", got, want, tt.wantMoreLines, exampleStart)
			}
		})
	}
}

func TestFooter_columnsStayApartAndInsideTheBody(t *testing.T) {
	// a value wider than a footer column in every column; 60 mm at 10 pt
	const wideValue = "Musterfirma Beratung und Vertrieb"
	setInfo := func(fields ...string) func(body map[string]any) {
		return func(body map[string]any) {
			for _, field := range fields {
				body["senderInfo"].(map[string]any)[field] = wideValue
			}
		}
	}
	logger := zerolog.Nop()
	documents := []struct {
		name     string
		document PdfType
		request  string
	}{
		// the first line of the invoice footer holds web, company name and bank name
		{name: "invoice", document: NewInvoice(&logger), request: exampleRequest(t, "pdfInvoiceExample.json", func(body map[string]any) {
			setInfo("web", "bankName")(body)
			body["senderAddress"].(map[string]any)["companyName"] = wideValue
		})},
		{name: "delivery note", document: NewDeliveryNode(&logger), request: exampleRequest(t, "pdfDeliveryNoteExample.json", setInfo("web", "phone", "email"))},
	}
	t.Chdir("..") // the font files live in the repository root
	measure := openSansMeasure(t)
	if width := widthOf(measure, wideValue, din5008a.FontSize10, ""); width <= footerColumn {
		t.Fatalf("the wide value is %.2f mm wide, want it wider than a %.2f mm footer column", width, footerColumn)
	}

	for _, d := range documents {
		t.Run(d.name, func(t *testing.T) {
			// the footer lies below the body text; the lowest body line of the examples has its baseline above y 250 mm
			var footer []shownText
			for _, text := range renderedTexts(t, d.document, d.request) {
				if text.baseline > 260 {
					footer = append(footer, text)
				}
			}
			if len(footer) == 0 {
				t.Fatalf("found no footer text")
			}

			const tolerance = 0.01 // positions are written rounded to 0.01 pt
			for i, a := range footer {
				aEnd := a.x + widthOf(measure, a.text, din5008a.FontSize10, "")
				if a.x < din5008a.BodyStartX-tolerance || aEnd > din5008a.BodyStopX+tolerance {
					t.Errorf("%q spans [%.2f, %.2f] mm, outside the body [25, 190]", a.text, a.x, aEnd)
				}
				for _, b := range footer[i+1:] {
					bEnd := b.x + widthOf(measure, b.text, din5008a.FontSize10, "")
					if math.Abs(a.baseline-b.baseline) < footerLineStep-tolerance && a.x < bEnd+5-tolerance && b.x < aEnd+5-tolerance {
						t.Errorf("%q [%.2f, %.2f] and %q [%.2f, %.2f] on the same line are less than 5 mm apart", a.text, a.x, aEnd, b.text, b.x, bEnd)
					}
				}
			}
		})
	}
}
