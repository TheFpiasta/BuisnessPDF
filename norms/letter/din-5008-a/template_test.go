package din5008a

import (
	"SimpleInvoice/generator"
	"bytes"
	"cmp"
	"errors"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func testGenerator(t *testing.T) *generator.PDFGenerator {
	t.Helper()

	logger := zerolog.Nop()
	pdfGen, err := generator.NewPDFGenerator(generator.MetaData{
		FontName: "Arial",
		FontGapY: 1,
		FontSize: 10,
		Unit:     "mm",
	}, false, &logger, func() {}, func(isLastPage bool) {})
	if err != nil {
		t.Fatalf("create generator: %v", err)
	}
	pdfGen.NewPage()

	return pdfGen
}

// assertMessage fails when err is nil or its message misses one of the wanted parts.
func assertMessage(t *testing.T, err error, wantParts ...string) {
	t.Helper()

	if err == nil {
		t.Fatalf("got no error, want one containing %q", wantParts)
	}

	for _, part := range wantParts {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not contain %q", err.Error(), part)
		}
	}
}

func TestFooter_outOfRangeStartNamesValueAndPageHeight(t *testing.T) {
	tests := []struct {
		name         string
		footerStartY float64
		wantParts    []string
	}{
		{name: "footer starts inside the body", footerStartY: 50, wantParts: []string{"Footer", "y 50.00", "(103.46, 297.00]"}},
		{name: "footer starts below the page", footerStartY: 300, wantParts: []string{"Footer", "y 300.00", "(103.46, 297.00]"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdfGen := testGenerator(t)

			_, err := Footer(func(maxFooterHeight float64) float64 { return tt.footerStartY }, pdfGen)

			assertMessage(t, err, tt.wantParts...)
		})
	}
}

func TestFooter_startInRangeGivesNoError(t *testing.T) {
	pdfGen := testGenerator(t)

	footerStartY, err := Footer(func(maxFooterHeight float64) float64 { return 280 }, pdfGen)

	if err != nil || footerStartY != 280 {
		t.Errorf("Footer() = %v, %v, want 280, nil", footerStartY, err)
	}
}

func infoLines(count int) []InfoData {
	var data []InfoData
	for n := 0; n < count; n++ {
		data = append(data, InfoData{Name: "Feld:", Value: "Wert"})
	}
	return data
}

func TestMetaInfo_staysInsideTheDINInfoBlock(t *testing.T) {
	tests := []struct {
		name      string
		data      []InfoData
		wantParts []string // empty means: no error
	}{
		{name: "three lines like the delivery note", data: infoLines(3)},
		// a 10 pt line plus the 3 mm line gap is 6.53 mm; 10 lines end at 32 + 10 * 6.53 - 3 = 94.28 mm
		{name: "ten lines end just above the block's bottom at 95 mm", data: infoLines(10)},
		{name: "eleven lines end below the block", data: infoLines(11), wantParts: []string{"MetaInfo", "11 info lines", "y 100.81", "95.00"}},
		{name: "fifteen lines like an invoice with 12 custom entries", data: infoLines(15), wantParts: []string{"MetaInfo", "15 info lines", "95.00"}},
		{name: "value too wide for the 75 mm block", data: []InfoData{{Name: "Projekt:", Value: strings.Repeat("W", 60)}}, wantParts: []string{"MetaInfo", "mm wide", "75.00"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdfGen := testGenerator(t)

			MetaInfo(pdfGen, tt.data)

			err := pdfGen.GetError()
			if len(tt.wantParts) == 0 {
				if err != nil {
					t.Fatalf("MetaInfo() error = %v, want none", err)
				}
				return
			}
			assertMessage(t, err, tt.wantParts...)
		})
	}
}

// letterGenerator returns a generator with the margins of a DIN 5008 letter (the body from 25 to 190 mm, the top margin
// at the sender field), the built-in font Arial at 10 pt with a 1 mm line gap, and its first page added.
func letterGenerator(t *testing.T) *generator.PDFGenerator {
	t.Helper()

	logger := zerolog.Nop()
	pdfGen, err := generator.NewPDFGenerator(generator.MetaData{
		FontName:    "Arial",
		FontGapY:    1,
		FontSize:    10,
		MarginLeft:  BodyStartX,
		MarginTop:   AddressSenderTextStartY,
		MarginRight: Width - BodyStopX,
		Unit:        "mm",
	}, false, &logger, func() {}, func(isLastPage bool) {})
	if err != nil {
		t.Fatalf("create generator: %v", err)
	}
	pdfGen.NewPage()

	return pdfGen
}

// mmPerPt converts points into mm: 1 pt is 1/72 inch, 1 inch is 25.4 mm.
const mmPerPt = 25.4 / 72

// printedLine is a text line the PDF shows: the left edge and the top of its line, in mm from the top left page corner, and its text.
type printedLine struct {
	x, top float64
	text   string
}

// textOperator matches one text the PDF library writes into a page: "BT <x> <y> Td (<text>)Tj ET", in pt from the bottom left corner.
var textOperator = regexp.MustCompile(`BT (-?[\d.]+) (-?[\d.]+) Td \((.*?)\)Tj ET`)

// printedLines closes the document, renders it uncompressed and returns the lines it shows from top to bottom, printed in a built-in font
// at fontSize (pt) without parentheses in the text.
func printedLines(t *testing.T, pdfGen *generator.PDFGenerator, fontSize float64) []printedLine {
	t.Helper()

	pdfGen.GetPdf().SetCompression(false)
	var output bytes.Buffer
	if err := pdfGen.GetPdf().Output(&output); err != nil {
		t.Fatalf("render PDF: %v", err)
	}

	var lines []printedLine
	for _, match := range textOperator.FindAllStringSubmatch(output.String(), -1) {
		x, _ := strconv.ParseFloat(match[1], 64)
		y, _ := strconv.ParseFloat(match[2], 64)
		// the library puts the baseline of a line as tall as the font 0.8 font sizes below the line's top
		baseline := Height - y*mmPerPt
		lines = append(lines, printedLine{x: x * mmPerPt, top: baseline - 0.8*fontSize*mmPerPt, text: match[3]})
	}
	slices.SortStableFunc(lines, func(a, b printedLine) int { return cmp.Compare(a.top, b.top) })

	return lines
}

// assertLinesInField checks that every line lies inside the field [left, right] x [top, bottom] (mm, the line as tall as
// fontSize in pt) and that no two lines share a row: the tops of all lines are at least lineStep apart.
func assertLinesInField(t *testing.T, pdfGen *generator.PDFGenerator, lines []printedLine, fontSize float64, lineStep float64, left, right, top, bottom float64) {
	t.Helper()

	const tolerance = 0.01 // the library writes positions rounded to 0.01 pt and measures text in 1/1000 of the font size
	for _, line := range lines {
		width := pdfGen.ComputeStringLength(line.text)
		if line.x < left-tolerance || line.x+width > right+tolerance || line.top < top-tolerance || line.top+fontSize*mmPerPt > bottom+tolerance {
			t.Errorf("line %q spans [%.2f, %.2f] x [%.2f, %.2f] mm, outside the field [%.2f, %.2f] x [%.2f, %.2f]",
				line.text, line.x, line.x+width, line.top, line.top+fontSize*mmPerPt, left, right, top, bottom)
		}
	}
	for i := range lines {
		for j := i + 1; j < len(lines); j++ {
			if math.Abs(lines[i].top-lines[j].top) < lineStep-tolerance {
				t.Errorf("lines %q and %q overlap: their tops are %.2f mm apart, a line step is %.2f mm", lines[i].text, lines[j].text, math.Abs(lines[i].top-lines[j].top), lineStep)
			}
		}
	}
}

func TestSenderAdresse_returnAddressStaysInsideTheSenderFieldWithoutOverlap(t *testing.T) {
	const senderLineStep = FontSizeSender8*mmPerPt + FontGabSender8
	sender := func(companyName string, road string) FullAdresse {
		var address FullAdresse
		address.CompanyName = companyName
		address.Address.Road = road
		address.Address.HouseNumber = "42"
		address.Address.ZipCode = "01234"
		address.Address.CityName = "Musterstadt"
		return address
	}
	longName := strings.Repeat("Mustermann und Partner Gesellschaft ", 3)

	tests := []struct {
		name        string
		address     FullAdresse
		minLines    int    // one line each, plus at least one for a text wider than the 80 mm field
		companyText string // the start of the line block of the company and name, printed below the road block
	}{
		{name: "one line each", address: sender("Musterfirma GbR", "Musterstrasse"), minLines: 2, companyText: "Musterfirma GbR"},
		{name: "a company name wider than the field wraps", address: sender(longName, "Musterstrasse"), minLines: 3, companyText: "Mustermann"},
		{name: "a road wider than the field wraps", address: sender("Musterfirma GbR", strings.Repeat("Lange Strasse ", 6)), minLines: 3, companyText: "Musterfirma GbR"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdfGen := letterGenerator(t)

			SenderAdresse(pdfGen, tt.address)

			if err := pdfGen.GetError(); err != nil {
				t.Fatalf("SenderAdresse() error = %v", err)
			}
			pdfGen.SetFontSize(FontSizeSender8)
			lines := printedLines(t, pdfGen, FontSizeSender8)
			if len(lines) < tt.minLines {
				t.Fatalf("printed %d lines, want at least %d: %+v", len(lines), tt.minLines, lines)
			}
			assertLinesInField(t, pdfGen, lines, FontSizeSender8, senderLineStep, AddressSenderTextStartX, AddressSenderTextStopX, AddressSenderTextStartY, AddressSenderTextStopY)
			// the last line keeps its place: one 10 pt line plus the 1 mm gap above the field's bottom
			if last := lines[len(lines)-1]; math.Abs(last.top-(AddressSenderTextStopY-(10*mmPerPt+1))) > 0.01 {
				t.Errorf("last line %q starts at y %.2f, want %.2f", last.text, last.top, AddressSenderTextStopY-(10*mmPerPt+1))
			}
			// the road block lies above the block of the company and name, which starts with companyText
			firstCompanyLine := slices.IndexFunc(lines, func(line printedLine) bool { return strings.HasPrefix(line.text, tt.companyText) })
			for i, line := range lines {
				isRoad := strings.Contains(line.text, "Strasse") || strings.Contains(line.text, "Musterstadt")
				if isRoad != (i < firstCompanyLine) {
					t.Errorf("line %d %q is on the wrong side of the company block starting at line %d", i, line.text, firstCompanyLine)
				}
			}
		})
	}

	t.Run("a return address taller than the field is an error", func(t *testing.T) {
		pdfGen := letterGenerator(t)

		SenderAdresse(pdfGen, sender(strings.Repeat(longName, 3), "Musterstrasse"))

		assertMessage(t, pdfGen.GetError(), "SenderAdresse", "DIN 5008 sender field")
	})
}

func TestReceiverAdresse_addressStaysInsideTheReceiverFieldWithoutOverlap(t *testing.T) {
	const receiverLineStep = FontSize10*mmPerPt + FontGabSender8
	receiver := func(road string) FullAdresse {
		var address FullAdresse
		address.CompanyName = "Musterfirma GbR"
		address.Address.Road = road
		address.Address.HouseNumber = "11a"
		address.Address.ZipCode = "04321"
		address.Address.CityName = "Catcity"
		return address
	}

	t.Run("a road wider than the field wraps inside it", func(t *testing.T) {
		pdfGen := letterGenerator(t)

		ReceiverAdresse(pdfGen, receiver(strings.Repeat("Lange Strasse ", 6)))

		if err := pdfGen.GetError(); err != nil {
			t.Fatalf("ReceiverAdresse() error = %v", err)
		}
		pdfGen.SetFontSize(FontSize10)
		lines := printedLines(t, pdfGen, FontSize10)
		if len(lines) < 4 {
			t.Fatalf("printed %d lines, want the road wrapped: %+v", len(lines), lines)
		}
		assertLinesInField(t, pdfGen, lines, FontSize10, receiverLineStep, AddressReceiverTextStartX, AddressReceiverTextStopX, AddressReceiverTextStartY, AddressReceiverTextStopY)
	})

	t.Run("an address taller than the field is an error", func(t *testing.T) {
		pdfGen := letterGenerator(t)

		ReceiverAdresse(pdfGen, receiver(strings.Repeat("Lange Strasse ", 30)))

		assertMessage(t, pdfGen.GetError(), "ReceiverAdresse", "DIN 5008 receiver field")
	})
}

func TestMetaInfo_entryReachingPastTheBodyMarginButInsideTheBlockStaysOneLine(t *testing.T) {
	// the body ends at 190 mm, the info block at 200 mm
	pdfGen := letterGenerator(t)
	pdfGen.SetFontSize(FontSize10)
	name, value := "Rechnungsnummer:", "Website-Relaunch 2023"
	nameWidth, valueWidth := pdfGen.ComputeStringLength(name), pdfGen.ComputeStringLength(value)
	if valueStart := MetaInfoStartX + nameWidth + 2; valueStart+valueWidth <= BodyStopX || nameWidth+2+valueWidth > MetaInfoStopX-MetaInfoStartX {
		t.Fatalf("value spans [%.2f, %.2f] mm, want it to cross the body margin %.2f and fit the block", valueStart, valueStart+valueWidth, float64(BodyStopX))
	}

	MetaInfo(pdfGen, []InfoData{{Name: "Kundennummer:", Value: "K-321"}, {Name: name, Value: value}, {Name: "Datum:", Value: "11.01.2023"}})

	if err := pdfGen.GetError(); err != nil {
		t.Fatalf("MetaInfo() error = %v", err)
	}
	// three entries, one 10 pt line (25.4/72 mm per pt) and one 3 mm gap each
	if _, y := pdfGen.GetCursor(); math.Abs(y-(MetaInfoStartY+3*(10*25.4/72+FontGab10))) > 1e-9 {
		t.Errorf("cursor y after the values = %.4f, want %.4f (one line per entry)", y, MetaInfoStartY+3*(10*25.4/72+FontGab10))
	}
}

func TestMimeImageHeader_invalidURLNamesStepAndWrapsParseError(t *testing.T) {
	pdfGen := testGenerator(t)

	MimeImageHeader(pdfGen, "http://[::1")

	err := pdfGen.GetError()
	assertMessage(t, err, "MimeImageHeader: parse logo URL", "http://[::1")
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		t.Errorf("error %q does not wrap the *url.Error of url.Parse", err)
	}
}
