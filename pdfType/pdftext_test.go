package pdfType

import (
	"SimpleInvoice/generator"
	"bytes"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/rs/zerolog"
)

// mmPerPt converts points into mm: 1 pt is 1/72 inch, 1 inch is 25.4 mm.
const mmPerPt = 25.4 / 72

// shownText is a text a rendered page shows: its left edge and its baseline in mm from the top left page corner.
type shownText struct {
	x, baseline float64
	text        string
}

// textOperator matches one text the PDF library writes: "BT <x> <y> Td (<escaped text>)Tj ET", in pt from the bottom left corner.
var textOperator = regexp.MustCompile(`(?s)BT (-?[\d.]+) (-?[\d.]+) Td \(((?:[^\\)]|\\.)*)\)Tj ET`)

// renderedTexts generates the document of request uncompressed and returns the texts of its pages,
// printed in OpenSans: the PDF library writes them as UTF-16BE, escaping "\", "(", ")" and "\r".
func renderedTexts(t *testing.T, document PdfType, request string) []shownText {
	t.Helper()

	if err := document.SetDataFromRequest(httptest.NewRequest("POST", "/", strings.NewReader(request))); err != nil {
		t.Fatalf("read request: %v", err)
	}
	pdf, err := document.GeneratePDF()
	if err != nil {
		t.Fatalf("GeneratePDF() error = %v", err)
	}
	pdf.SetCompression(false)
	var output bytes.Buffer
	if err := pdf.Output(&output); err != nil {
		t.Fatalf("write PDF: %v", err)
	}

	_, pageHeight := pdf.GetPageSize()
	var texts []shownText
	for _, match := range textOperator.FindAllSubmatch(output.Bytes(), -1) {
		x, _ := strconv.ParseFloat(string(match[1]), 64)
		y, _ := strconv.ParseFloat(string(match[2]), 64)
		texts = append(texts, shownText{x: x * mmPerPt, baseline: pageHeight - y*mmPerPt, text: decodePdfString(match[3])})
	}

	return texts
}

// decodePdfString removes the PDF string escapes from raw and decodes the UTF-16BE text.
func decodePdfString(raw []byte) string {
	var unescaped []byte
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\\' && i+1 < len(raw) {
			i++
			if raw[i] == 'r' {
				unescaped = append(unescaped, '\r')
				continue
			}
		}
		unescaped = append(unescaped, raw[i])
	}

	units := make([]uint16, 0, len(unescaped)/2)
	for i := 0; i+1 < len(unescaped); i += 2 {
		units = append(units, uint16(unescaped[i])<<8|uint16(unescaped[i+1]))
	}
	return string(utf16.Decode(units))
}

// openSansMeasure returns a generator that measures text in OpenSans; the working directory must hold the fonts directory.
func openSansMeasure(t *testing.T) *generator.PDFGenerator {
	t.Helper()

	logger := zerolog.Nop()
	measure, err := generator.NewPDFGenerator(generator.MetaData{FontName: generator.FontOpenSans, FontSize: 10, Unit: "mm"}, false, &logger, func() {}, func(isLastPage bool) {})
	if err != nil {
		t.Fatalf("create generator: %v", err)
	}
	measure.NewPage()

	return measure
}

// widthOf returns the width of text in OpenSans at fontSize (pt) and styleStr, in mm.
func widthOf(measure *generator.PDFGenerator, text string, fontSize float64, styleStr string) float64 {
	measure.SetFontSize(fontSize)
	measure.GetPdf().SetFont(generator.FontOpenSans, styleStr, fontSize)
	return measure.ComputeStringLength(text)
}
