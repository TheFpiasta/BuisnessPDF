package din5008a

import (
	"SimpleInvoice/config"
	"SimpleInvoice/generator"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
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

// assertFitError fails when err is no FitError or the text it has for the client misses one of the wanted parts.
func assertFitError(t *testing.T, err error, wantParts ...string) {
	t.Helper()

	var fitError *FitError
	if !errors.As(err, &fitError) {
		t.Fatalf("error %v is no *FitError", err)
	}
	for _, part := range wantParts {
		if !strings.Contains(fitError.Message, part) {
			t.Errorf("client text %q does not contain %q", fitError.Message, part)
		}
	}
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
		{name: "eleven lines end below the block", data: infoLines(11), wantParts: []string{"info block is too long", "needs 11 lines", "holds 10"}},
		{name: "fifteen lines like an invoice with 12 custom entries", data: infoLines(15), wantParts: []string{"info block is too long", "needs 15 lines", "holds 10"}},
		{name: "a value with a line break takes two lines", data: append(infoLines(9), InfoData{Name: "Projekt:", Value: "Zeile 1\nZeile 2"}), wantParts: []string{"needs 11 lines", "holds 10"}},
		{name: "value too wide for the 75 mm block", data: []InfoData{{Name: "Projekt:", Value: strings.Repeat("W", 60)}}, wantParts: []string{`"Projekt:"`, `"` + strings.Repeat("W", 60) + `"`, "too long for the DIN 5008 info block", "75.00 mm"}},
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
			assertMessage(t, err, "MetaInfo")
			assertFitError(t, err, tt.wantParts...)
		})
	}
}

// infoRow is the name and the value MetaInfo printed on one row, found by their text.
func infoRow(t *testing.T, lines []printedLine, name string, value string) (nameLine printedLine, valueLine printedLine) {
	t.Helper()

	for _, line := range lines {
		switch line.text {
		case name:
			nameLine = line
		case value:
			valueLine = line
		}
	}
	if nameLine.text == "" || valueLine.text == "" {
		t.Fatalf("found name %q and value %q in %+v, want both", nameLine.text, valueLine.text, lines)
	}

	return nameLine, valueLine
}

func TestMetaInfo_everyValueStaysNextToItsName(t *testing.T) {
	tests := []struct {
		name     string
		data     []InfoData
		rows     [][2]string // the name and the value that have to share a row
		notShown string      // a name that must not be printed, empty for none
	}{
		{
			name:     "an entry with an empty value is dropped with its name",
			data:     []InfoData{{Name: "Kundennummer:", Value: ""}, {Name: "Rechnungsnummer:", Value: "R-123"}, {Name: "Datum:", Value: "11.01.2023"}},
			rows:     [][2]string{{"Rechnungsnummer:", "R-123"}, {"Datum:", "11.01.2023"}},
			notShown: "Kundennummer:",
		},
		{
			name: "a value with a line break does not move the rows below it",
			data: []InfoData{{Name: "Projekt:", Value: "Zeile 1\nZeile 2"}, {Name: "Datum:", Value: "11.01.2023"}},
			rows: [][2]string{{"Projekt:", "Zeile 1"}, {"Datum:", "11.01.2023"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdfGen := letterGenerator(t)

			MetaInfo(pdfGen, tt.data)

			if err := pdfGen.GetError(); err != nil {
				t.Fatalf("MetaInfo() error = %v", err)
			}
			lines := printedLines(t, pdfGen, FontSize10)
			previousTop := 0.
			for _, row := range tt.rows {
				nameLine, valueLine := infoRow(t, lines, row[0], row[1])
				if math.Abs(nameLine.top-valueLine.top) > 0.01 {
					t.Errorf("name %q at y %.2f and value %q at y %.2f, want them on one row", row[0], nameLine.top, row[1], valueLine.top)
				}
				if nameLine.top <= previousTop {
					t.Errorf("row %q at y %.2f is not below the row before at y %.2f", row[0], nameLine.top, previousTop)
				}
				previousTop = nameLine.top
			}
			for _, line := range lines {
				if tt.notShown != "" && line.text == tt.notShown {
					t.Errorf("printed %q, want it dropped", tt.notShown)
				}
			}
		})
	}
}

// drawnLine is a line drawn on a page: its start and end point in mm from the top left page corner.
type drawnLine struct {
	x1, y1, x2, y2 float64
}

// lineOperator matches one line the PDF library draws: "<x1> <y1> m <x2> <y2> l S", in pt from the bottom left corner.
var lineOperator = regexp.MustCompile(`(-?[\d.]+) (-?[\d.]+) m (-?[\d.]+) (-?[\d.]+) l S`)

// drawnLines closes the document, renders it uncompressed and returns the lines it draws.
func drawnLines(t *testing.T, pdfGen *generator.PDFGenerator) []drawnLine {
	t.Helper()

	pdfGen.GetPdf().SetCompression(false)
	var output bytes.Buffer
	if err := pdfGen.GetPdf().Output(&output); err != nil {
		t.Fatalf("render PDF: %v", err)
	}

	var lines []drawnLine
	for _, match := range lineOperator.FindAllStringSubmatch(output.String(), -1) {
		var point [4]float64
		for i := range point {
			point[i], _ = strconv.ParseFloat(match[i+1], 64)
		}
		lines = append(lines, drawnLine{x1: point[0] * mmPerPt, y1: Height - point[1]*mmPerPt, x2: point[2] * mmPerPt, y2: Height - point[3]*mmPerPt})
	}

	return lines
}

func TestMetaInfo_withoutAnyValueDrawsNothing(t *testing.T) {
	tests := []struct {
		name string
		data []InfoData
	}{
		{name: "no entries", data: nil},
		{name: "only empty values", data: []InfoData{{Name: "Kundennummer:", Value: ""}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdfGen := letterGenerator(t)

			MetaInfo(pdfGen, tt.data)

			if err := pdfGen.GetError(); err != nil {
				t.Fatalf("MetaInfo() error = %v", err)
			}
			if lines := drawnLines(t, pdfGen); len(lines) != 0 {
				t.Errorf("drew %+v, want nothing", lines)
			}
		})
	}
}

func TestMetaInfo_valueColumnPastTheBodyMarginPrints(t *testing.T) {
	// the name takes most of the 75 mm block, so its value starts right of the body margin at 190 mm
	pdfGen := letterGenerator(t)
	name := strings.Repeat("W", 20)
	if width := pdfGen.ComputeStringLength(name); MetaInfoStartX+width+2 <= BodyStopX {
		t.Fatalf("the name is %.2f mm wide, want its value to start right of %.2f mm", width, float64(BodyStopX))
	}

	MetaInfo(pdfGen, []InfoData{{Name: name, Value: "K1"}})

	if err := pdfGen.GetError(); err != nil {
		t.Fatalf("MetaInfo() error = %v", err)
	}
	_, value := infoRow(t, printedLines(t, pdfGen, FontSize10), name, "K1")
	if value.x <= BodyStopX {
		t.Errorf("value starts at x %.2f, want it right of the body margin %.2f", value.x, float64(BodyStopX))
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

func TestSenderAddress_returnAddressStaysInsideTheSenderFieldWithoutOverlap(t *testing.T) {
	// the sender field is set in 8 pt with a 0.5 mm line gap
	const senderLineStep = 8*mmPerPt + 0.5
	sender := func(companyName string, road string) FullAddress {
		var address FullAddress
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
		address     FullAddress
		minLines    int    // one line each, plus at least one for a text wider than the 80 mm field
		companyText string // the start of the line block of the company and name, printed above the road block
	}{
		{name: "one line each", address: sender("Musterfirma GbR", "Musterstrasse"), minLines: 2, companyText: "Musterfirma GbR"},
		{name: "a company name wider than the field wraps", address: sender(longName, "Musterstrasse"), minLines: 3, companyText: "Mustermann"},
		{name: "a road wider than the field wraps", address: sender("Musterfirma GbR", strings.Repeat("Lange Strasse ", 6)), minLines: 3, companyText: "Musterfirma GbR"},
	}
	for _, tt := range tests {
		// the place of the lines must not depend on the font size and line gap the generator had before
		for _, before := range []struct{ size, gap float64 }{{size: 10, gap: 1.3}, {size: 12, gap: 3}} {
			t.Run(fmt.Sprintf("%s, %g pt and %g mm before", tt.name, before.size, before.gap), func(t *testing.T) {
				pdfGen := letterGenerator(t)
				pdfGen.SetFontSize(before.size)
				pdfGen.SetFontGapY(before.gap)

				SenderAddress(pdfGen, tt.address)

				if err := pdfGen.GetError(); err != nil {
					t.Fatalf("SenderAddress() error = %v", err)
				}
				// the generator gets back the size and gap it had
				if pdfGen.GetFontSize() != before.size || pdfGen.GetFontGapY() != before.gap {
					t.Errorf("after SenderAddress the generator has %g pt and %g mm, want %g pt and %g mm", pdfGen.GetFontSize(), pdfGen.GetFontGapY(), before.size, before.gap)
				}
				pdfGen.SetFontSize(FontSizeSender8)
				lines := printedLines(t, pdfGen, FontSizeSender8)
				if len(lines) < tt.minLines {
					t.Fatalf("printed %d lines, want at least %d: %+v", len(lines), tt.minLines, lines)
				}
				assertLinesInField(t, pdfGen, lines, FontSizeSender8, senderLineStep, AddressSenderTextStartX, AddressSenderTextStopX, AddressSenderTextStartY, AddressSenderTextStopY)
				// the text is written upwards from the field's bottom: the last line starts one sender line step above it
				if last := lines[len(lines)-1]; math.Abs(last.top-(AddressSenderTextStopY-senderLineStep)) > 0.01 {
					t.Errorf("last line %q starts at y %.2f, want %.2f", last.text, last.top, AddressSenderTextStopY-senderLineStep)
				}
				// the lines follow each other one sender line step apart
				for i := 1; i < len(lines); i++ {
					if step := lines[i].top - lines[i-1].top; math.Abs(step-senderLineStep) > 0.01 {
						t.Errorf("lines %q and %q are %.2f mm apart, want %.2f", lines[i-1].text, lines[i].text, step, senderLineStep)
					}
				}
				// the block of the company and name, which starts with companyText, lies above the road block
				firstRoadLine := slices.IndexFunc(lines, func(line printedLine) bool {
					return strings.Contains(line.text, "Strasse") || strings.Contains(line.text, "Musterstadt")
				})
				if !strings.HasPrefix(lines[0].text, tt.companyText) {
					t.Errorf("first line %q, want the company block starting with %q", lines[0].text, tt.companyText)
				}
				for i, line := range lines[firstRoadLine:] {
					if strings.HasPrefix(line.text, tt.companyText) {
						t.Errorf("line %d %q of the company block lies below the road block", firstRoadLine+i, line.text)
					}
				}
			})
		}
	}

	t.Run("a return address taller than the field is a fit error", func(t *testing.T) {
		pdfGen := letterGenerator(t)

		SenderAddress(pdfGen, sender(strings.Repeat(longName, 3), "Musterstrasse"))

		assertMessage(t, pdfGen.GetError(), "SenderAddress")
		assertFitError(t, pdfGen.GetError(), "sender address is too long for the DIN 5008 sender field", "holds 5")
	})
}

func TestReceiverAddress_nameJoinsOnlyItsGivenParts(t *testing.T) {
	tests := []struct {
		name                     string
		title, forename, surname string
		wantNameLine             string
	}{
		{name: "title and surname without forename", title: "Dr.", surname: "Mustermann", wantNameLine: "Dr. Mustermann"},
		{name: "forename only", forename: "Max", wantNameLine: "Max"},
		{name: "all parts", title: "Prof.", forename: "Max", surname: "Mustermann", wantNameLine: "Prof. Max Mustermann"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var address FullAddress
			address.NameTitle, address.FullForename, address.FullSurname = tt.title, tt.forename, tt.surname
			address.Address.Road, address.Address.ZipCode, address.Address.CityName = "Musterstrasse", "04321", "Catcity"
			pdfGen := letterGenerator(t)

			ReceiverAddress(pdfGen, address)

			if err := pdfGen.GetError(); err != nil {
				t.Fatalf("ReceiverAddress() error = %v", err)
			}
			pdfGen.SetFontSize(FontSize10)
			lines := printedLines(t, pdfGen, FontSize10)
			// the name line is the first line, the road line without a house number has no trailing space
			if len(lines) != 3 || lines[0].text != tt.wantNameLine || lines[1].text != "Musterstrasse" {
				t.Errorf("printed %+v, want the name line %q, then %q", lines, tt.wantNameLine, "Musterstrasse")
			}
		})
	}
}

func TestReceiverAddress_addressStaysInsideTheReceiverFieldWithoutOverlap(t *testing.T) {
	// the receiver field is set in 10 pt with a 1 mm line gap, which matches the 6 lines of the field in the DIN 5008 template
	const receiverLineStep = 10*mmPerPt + 1
	receiver := func(road string) FullAddress {
		var address FullAddress
		address.CompanyName = "Musterfirma GbR"
		address.Address.Road = road
		address.Address.HouseNumber = "11a"
		address.Address.ZipCode = "04321"
		address.Address.CityName = "Catcity"
		return address
	}

	t.Run("a road wider than the field wraps inside it", func(t *testing.T) {
		pdfGen := letterGenerator(t)

		ReceiverAddress(pdfGen, receiver(strings.Repeat("Lange Strasse ", 6)))

		if err := pdfGen.GetError(); err != nil {
			t.Fatalf("ReceiverAddress() error = %v", err)
		}
		pdfGen.SetFontSize(FontSize10)
		lines := printedLines(t, pdfGen, FontSize10)
		if len(lines) < 4 {
			t.Fatalf("printed %d lines, want the road wrapped: %+v", len(lines), lines)
		}
		assertLinesInField(t, pdfGen, lines, FontSize10, receiverLineStep, AddressReceiverTextStartX, AddressReceiverTextStopX, AddressReceiverTextStartY, AddressReceiverTextStopY)
		for i := 1; i < len(lines); i++ {
			if step := lines[i].top - lines[i-1].top; math.Abs(step-receiverLineStep) > 0.01 {
				t.Errorf("lines %q and %q are %.2f mm apart, want %.2f", lines[i-1].text, lines[i].text, step, receiverLineStep)
			}
		}
	})

	t.Run("an address taller than the field is a fit error", func(t *testing.T) {
		pdfGen := letterGenerator(t)

		ReceiverAddress(pdfGen, receiver(strings.Repeat("Lange Strasse ", 30)))

		assertMessage(t, pdfGen.GetError(), "ReceiverAddress")
		assertFitError(t, pdfGen.GetError(), "receiver address is too long for the DIN 5008 receiver field", "holds 6")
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
	// three entries, each name and value on one line: six printed lines, the long value whole on its name's row
	lines := printedLines(t, pdfGen, FontSize10)
	if len(lines) != 6 {
		t.Errorf("printed %+v, want one line per name and value", lines)
	}
	if nameLine, valueLine := infoRow(t, lines, name, value); math.Abs(nameLine.top-valueLine.top) > 0.01 {
		t.Errorf("value %q at y %.2f, want it on the row of its name at y %.2f", value, valueLine.top, nameLine.top)
	}
}

func TestFooter_aPageBreakKeepsTheLineGapOfTheBody(t *testing.T) {
	logger := zerolog.Nop()
	var pdfGen *generator.PDFGenerator
	pdfGen, err := generator.NewPDFGenerator(generator.MetaData{FontName: "Arial", FontGapY: 1.3, FontSize: 10, Unit: "mm"}, false, &logger, func() {},
		func(isLastPage bool) {
			if _, err := Footer(func(maxFooterHeight float64) float64 { return 280 }, pdfGen); err != nil {
				t.Errorf("Footer() error = %v", err)
			}
		})
	if err != nil {
		t.Fatalf("create generator: %v", err)
	}
	pdfGen.NewPage()
	// the body text of a letter: 12 pt with its 3.6 mm gap
	pdfGen.SetFontSize(12)
	pdfGen.SetFontGapY(3.6)

	// the footer of the first page runs inside the page break
	pdfGen.NewPage()

	if pdfGen.GetFontSize() != 12 || pdfGen.GetFontGapY() != 3.6 {
		t.Errorf("after the page break the body has %g pt and %g mm, want 12 pt and 3.6 mm", pdfGen.GetFontSize(), pdfGen.GetFontGapY())
	}
}

// pagesGenerator returns letterGenerator with bottom margin marginBottom (the automatic page break on) and pages pages.
func pagesGenerator(t *testing.T, marginBottom float64, pages int) *generator.PDFGenerator {
	t.Helper()

	logger := zerolog.Nop()
	pdfGen, err := generator.NewPDFGenerator(generator.MetaData{
		FontName:     "Arial",
		FontGapY:     1,
		FontSize:     10,
		MarginLeft:   BodyStartX,
		MarginTop:    AddressSenderTextStartY,
		MarginRight:  Width - BodyStopX,
		MarginBottom: marginBottom,
		Unit:         "mm",
	}, false, &logger, func() {}, func(isLastPage bool) {})
	if err != nil {
		t.Fatalf("create generator: %v", err)
	}
	for range pages {
		pdfGen.NewPage()
	}

	return pdfGen
}

func TestPageNumberingCustom_footerStartOutsideTheFooterRangeIsAnErrorNamingIt(t *testing.T) {
	for _, footerStartY := range []float64{0, 50, 300} {
		t.Run(fmt.Sprint(footerStartY), func(t *testing.T) {
			pdfGen := pagesGenerator(t, 0, 2)

			PageNumberingCustom("Seite", pdfGen, footerStartY, false)

			assertMessage(t, pdfGen.GetError(), "PageNumberingCustom", fmt.Sprintf("footerStartY %.2f", footerStartY), "(103.46, 297.00]")
		})
	}
}

func TestPageNumberingCustom_pageNumberBelowTheBreakAddsNoPageAndKeepsTheBreakSetting(t *testing.T) {
	// the body ends 20 mm above the page bottom, the page numbers lie below that, above a footer starting at 292 mm
	pdfGen := pagesGenerator(t, 20, 2)

	PageNumberingCustom("Seite", pdfGen, 292, false)

	if err := pdfGen.GetError(); err != nil {
		t.Fatalf("PageNumberingCustom() error = %v", err)
	}
	if pages := pdfGen.GetTotalNumber(); pages != 2 {
		t.Errorf("the document has %d pages, want 2", pages)
	}
	if auto, margin := pdfGen.GetPdf().GetAutoPageBreak(); !auto || margin != 20 {
		t.Errorf("automatic page break is %t at %g mm, want on at 20 mm", auto, margin)
	}
}

func TestPageNumberMarginBottom_bodyEndsTheMarginAboveThePrintedPageNumber(t *testing.T) {
	const footerStartY = 280.
	pdfGen := pagesGenerator(t, 0, 2)

	PageNumberingCustom("Seite", pdfGen, footerStartY, false)

	if err := pdfGen.GetError(); err != nil {
		t.Fatalf("PageNumberingCustom() error = %v", err)
	}
	lines := printedLines(t, pdfGen, 10)
	if len(lines) != 2 {
		t.Fatalf("printed %+v, want one page number per page", lines)
	}
	// the 10 pt page number ends 4.23 mm above the footer, the body ends 4.23 mm above the page number
	wantTop := footerStartY - 4.23 - 10*mmPerPt
	for _, line := range lines {
		if math.Abs(line.top-wantTop) > 0.01 {
			t.Errorf("page number %q starts at y %.2f, want %.2f", line.text, line.top, wantTop)
		}
	}
	if got, want := PageNumberMarginBottom(footerStartY), Height-(wantTop-4.23); math.Abs(got-want) > 1e-9 {
		t.Errorf("PageNumberMarginBottom(%g) = %.4f, want %.4f", footerStartY, got, want)
	}
}

func TestSetContentTextStyle_appliesTheConfiguredDINSizeWithItsGap(t *testing.T) {
	keepContentTextSize := func(t *testing.T, size float64) {
		t.Helper()
		previous := config.Pdf.ContentTextSize
		config.Pdf.ContentTextSize = size
		t.Cleanup(func() { config.Pdf.ContentTextSize = previous })
	}
	// the DIN 5008 content text sizes with their line gaps
	for _, tt := range []struct{ size, gap float64 }{{size: 10, gap: 3}, {size: 11, gap: 3.3}, {size: 12, gap: 3.6}} {
		t.Run(fmt.Sprintf("%g pt", tt.size), func(t *testing.T) {
			keepContentTextSize(t, tt.size)
			pdfGen := letterGenerator(t)

			SetContentTextStyle(pdfGen)

			if pdfGen.GetError() != nil || pdfGen.GetFontSize() != tt.size || pdfGen.GetFontGapY() != tt.gap {
				t.Errorf("generator has %g pt and %g mm (error %v), want %g pt and %g mm", pdfGen.GetFontSize(), pdfGen.GetFontGapY(), pdfGen.GetError(), tt.size, tt.gap)
			}
		})
	}

	for _, size := range []float64{0, 9, 10.5, 13} {
		t.Run(fmt.Sprintf("%g pt is an error", size), func(t *testing.T) {
			keepContentTextSize(t, size)
			pdfGen := letterGenerator(t)

			SetContentTextStyle(pdfGen)

			assertMessage(t, pdfGen.GetError(), "config.Pdf.ContentTextSize", "10, 11 or 12", fmt.Sprintf("got %g", size))
		})
	}
}

func TestShowDebugFrame_drawsEveryDINFieldAsAFrame(t *testing.T) {
	const marginBottom = 20.
	pdfGen := pagesGenerator(t, marginBottom, 1)
	logger := zerolog.Nop()

	ShowDebugFrame(pdfGen, &logger)

	if err := pdfGen.GetError(); err != nil {
		t.Fatalf("ShowDebugFrame() error = %v", err)
	}
	lines := drawnLines(t, pdfGen)
	// the fields of the DIN 5008 Form A template; the body reaches down to the bottom margin
	frames := []struct {
		name                     string
		left, top, right, bottom float64
	}{
		{name: "letterhead", left: 0, top: 0, right: 210, bottom: 27},
		{name: "sender", left: 25, top: 27, right: 105, bottom: 44.7},
		{name: "receiver", left: 25, top: 44.7, right: 105, bottom: 72},
		{name: "info block", left: 125, top: 32, right: 200, bottom: 95},
		{name: "body", left: 25, top: 103.46, right: 190, bottom: 297 - marginBottom},
	}
	if len(lines) != 4*len(frames) {
		t.Errorf("drew %d lines, want 4 for each of the %d frames", len(lines), len(frames))
	}
	const tolerance = 0.01 // the library writes positions rounded to 0.01 pt
	near := func(a, b float64) bool { return math.Abs(a-b) < tolerance }
	hasEdge := func(x1, y1, x2, y2 float64) bool {
		return slices.ContainsFunc(lines, func(l drawnLine) bool {
			return near(l.x1, x1) && near(l.y1, y1) && near(l.x2, x2) && near(l.y2, y2) || near(l.x1, x2) && near(l.y1, y2) && near(l.x2, x1) && near(l.y2, y1)
		})
	}
	for _, f := range frames {
		if !hasEdge(f.left, f.top, f.right, f.top) || !hasEdge(f.left, f.bottom, f.right, f.bottom) || !hasEdge(f.left, f.top, f.left, f.bottom) || !hasEdge(f.right, f.top, f.right, f.bottom) {
			t.Errorf("the %s frame [%g, %g] x [%g, %g] misses an edge in %+v", f.name, f.left, f.right, f.top, f.bottom, lines)
		}
	}
}

func TestRegisterLogo_invalidURLNamesStepAndWrapsParseError(t *testing.T) {
	pdfGen := testGenerator(t)

	name := RegisterLogo(pdfGen, "http://[::1")

	if name != "" {
		t.Errorf("RegisterLogo() = %q, want no name", name)
	}
	err := pdfGen.GetError()
	assertMessage(t, err, "RegisterLogo: parse logo URL", "http://[::1")
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		t.Errorf("error %q does not wrap the *url.Error of url.Parse", err)
	}
}

// allowEveryLogoURL allows every logo URL for the duration of the test.
func allowEveryLogoURL(t *testing.T) {
	t.Helper()

	previous := config.Logo.AllowedURLPatterns
	config.Logo.AllowedURLPatterns = []string{".*"}
	t.Cleanup(func() { config.Logo.AllowedURLPatterns = previous })
}

// logoServer serves a PNG of width x height pixels with status and Content-Type contentType for the duration of the test,
// or body in place of the PNG when it is not nil, allows every logo URL and returns its URL.
func logoServer(t *testing.T, status int, contentType string, width int, height int, body []byte) string {
	t.Helper()

	allowEveryLogoURL(t)
	if body == nil {
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
			t.Fatalf("encode test logo: %v", err)
		}
		body = encoded.Bytes()
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)

	return server.URL + "/logo.png"
}

// placedImage is an image placed on a page: its left and top edge and its width and height, in mm from the top left page corner.
type placedImage struct {
	x, top, width, height float64
}

// imageOperator matches the placement the PDF library writes for an image: "q <width> 0 0 <height> <x> <y> cm /I<name> Do Q",
// in pt from the bottom left corner.
var imageOperator = regexp.MustCompile(`q ([\d.]+) 0 0 ([\d.]+) (-?[\d.]+) (-?[\d.]+) cm /I\w+ Do Q`)

// placedImages closes the document, renders it uncompressed and returns the images it places.
func placedImages(t *testing.T, pdfGen *generator.PDFGenerator) []placedImage {
	t.Helper()

	pdfGen.GetPdf().SetCompression(false)
	var output bytes.Buffer
	if err := pdfGen.GetPdf().Output(&output); err != nil {
		t.Fatalf("render PDF: %v", err)
	}

	var images []placedImage
	for _, match := range imageOperator.FindAllStringSubmatch(output.String(), -1) {
		var value [4]float64
		for i := range value {
			value[i], _ = strconv.ParseFloat(match[i+1], 64)
		}
		width, height := value[0]*mmPerPt, value[1]*mmPerPt
		images = append(images, placedImage{x: value[2] * mmPerPt, top: Height - value[3]*mmPerPt - height, width: width, height: height})
	}

	return images
}

func TestRegisterLogo_logoThatCannotBeLoadedOrReadIsAnImageErrorAndTheHeaderPlacesNothing(t *testing.T) {
	tests := []struct {
		name       string
		logoURL    func(t *testing.T) string
		wantReason generator.ImageErrorReason
	}{
		{name: "unreachable host", logoURL: func(t *testing.T) string {
			server := httptest.NewServer(http.NotFoundHandler())
			server.Close()
			allowEveryLogoURL(t)
			return server.URL + "/logo.png"
		}, wantReason: generator.ImageNotLoaded},
		{name: "URL matching no allowed pattern", logoURL: func(t *testing.T) string {
			logoURL := logoServer(t, http.StatusOK, "image/png", 40, 20, nil)
			config.Logo.AllowedURLPatterns = nil // logoServer restores the patterns after the test
			return logoURL
		}, wantReason: generator.ImageNotAllowed},
		{name: "404", logoURL: func(t *testing.T) string { return logoServer(t, http.StatusNotFound, "image/png", 40, 20, nil) }, wantReason: generator.ImageNotLoaded},
		{name: "wrong Content-Type", logoURL: func(t *testing.T) string {
			return logoServer(t, http.StatusOK, "text/html", 0, 0, []byte("<html></html>"))
		}, wantReason: generator.ImageNotSupported},
		{name: "undecodable image", logoURL: func(t *testing.T) string { return logoServer(t, http.StatusOK, "image/png", 0, 0, []byte("no PNG")) }, wantReason: generator.ImageNotSupported},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdfGen := letterGenerator(t)

			name := RegisterLogo(pdfGen, tt.logoURL(t))
			MimeImageHeader(pdfGen, name, 0) // a header of a later page must not fail on the missing logo

			var imageError *generator.ImageError
			if err := pdfGen.GetError(); !errors.As(err, &imageError) || imageError.Reason != tt.wantReason {
				t.Fatalf("error = %v, want an *ImageError with reason %d", err, tt.wantReason)
			}
			pdfGen.GetPdf().ClearError() // the PDF library renders no document with an error
			if images := placedImages(t, pdfGen); len(images) != 0 {
				t.Errorf("placed %+v, want no logo", images)
			}
		})
	}
}

func TestMimeImageHeader_logoFitsTheLetterheadAndFollowsTheLogoScale(t *testing.T) {
	// the letterhead box: 5 mm below the page top, at most 22 mm high, right-aligned at 200 mm and at most 190 mm wide;
	// the library reads an image without resolution information at 72 dpi, so one pixel is one pt
	tests := []struct {
		name          string
		width, height int // the logo in pixels
		logoScale     float64
		want          placedImage
	}{
		{name: "a 2:1 logo takes the full height", width: 40, height: 20, logoScale: 0, want: placedImage{x: 156, top: 5, width: 44, height: 22}},
		{name: "logo scale 1 is the full size", width: 40, height: 20, logoScale: 1, want: placedImage{x: 156, top: 5, width: 44, height: 22}},
		{name: "logo scale 0.5 halves it", width: 40, height: 20, logoScale: 0.5, want: placedImage{x: 178, top: 5, width: 22, height: 11}},
		{name: "a tall logo takes the full height", width: 10, height: 100, logoScale: 0, want: placedImage{x: 197.8, top: 5, width: 2.2, height: 22}},
		{name: "a 20:1 logo takes the full width", width: 2000, height: 100, logoScale: 0, want: placedImage{x: 10, top: 5, width: 190, height: 9.5}},
		{name: "a 20:1 logo at logo scale 0.5 takes half the width", width: 2000, height: 100, logoScale: 0.5, want: placedImage{x: 105, top: 5, width: 95, height: 4.75}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdfGen := letterGenerator(t)
			name := RegisterLogo(pdfGen, logoServer(t, http.StatusOK, "image/png", tt.width, tt.height, nil))

			MimeImageHeader(pdfGen, name, tt.logoScale)

			if err := pdfGen.GetError(); err != nil {
				t.Fatalf("MimeImageHeader() error = %v", err)
			}
			images := placedImages(t, pdfGen)
			if len(images) != 1 {
				t.Fatalf("placed %+v, want one logo", images)
			}
			const tolerance = 0.01 // the library writes positions rounded to 0.01 pt
			got := images[0]
			if math.Abs(got.x-tt.want.x) > tolerance || math.Abs(got.top-tt.want.top) > tolerance || math.Abs(got.width-tt.want.width) > tolerance || math.Abs(got.height-tt.want.height) > tolerance {
				t.Errorf("logo at %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMimeImageHeader_logoScaleOutsideZeroToOneIsAnErrorNamingIt(t *testing.T) {
	for _, logoScale := range []float64{-0.5, 1.01, 2, math.NaN()} {
		t.Run(fmt.Sprint(logoScale), func(t *testing.T) {
			pdfGen := letterGenerator(t)
			name := RegisterLogo(pdfGen, logoServer(t, http.StatusOK, "image/png", 40, 20, nil))

			MimeImageHeader(pdfGen, name, logoScale)

			assertMessage(t, pdfGen.GetError(), "MimeImageHeader", "logoScale", fmt.Sprintf("got %g", logoScale))
		})
	}
}

func TestMimeImageHeader_logoThatIsNotRegisteredIsAnErrorNamingIt(t *testing.T) {
	pdfGen := letterGenerator(t)

	MimeImageHeader(pdfGen, "https://cdn.example.com/logo.png", 0)

	assertMessage(t, pdfGen.GetError(), "https://cdn.example.com/logo.png", "not registered")
}
