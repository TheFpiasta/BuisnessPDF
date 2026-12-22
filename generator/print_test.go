package generator

import (
	"bytes"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// loremIpsum is a text many times wider than an A4 page at 12 pt, with no word wider than 30 mm.
const loremIpsum = "Lorem ipsum dolor sit amet, consetetur sadipscing elitr, " +
	"sed diam nonumy eirmod tempor invidunt ut labore et dolore magna aliquyam erat, " +
	"sed diam voluptua. At vero eos et accusam et justo duo dolores et ea rebum. " +
	"Stet clita kasd gubergren, no sea takimata sanctus est Lorem ipsum dolor sit amet."

// textPrintFunctions are the two text print functions; lineEnds tells whether the function ends with a NewLine.
var textPrintFunctions = []struct {
	name     string
	print    func(core *PDFGenerator, text string, styleStr string, alignStr string, maxWidth ...float64)
	lineEnds bool
}{
	{name: "PrintPdfText", print: (*PDFGenerator).PrintPdfText},
	{name: "PrintLnPdfText", print: (*PDFGenerator).PrintLnPdfText, lineEnds: true},
}

// printedText is a text the PDF shows: the start x and the baseline y in pt, measured from the bottom left page corner.
type printedText struct {
	x, y float64
	text string
}

// textOperator matches one text the PDF library writes into a page: "BT <x> <y> Td (<text>)Tj ET".
var textOperator = regexp.MustCompile(`(?s)BT (-?[\d.]+) (-?[\d.]+) Td \((.*?)\)Tj ET`)

// printedPages closes the document, renders it uncompressed and returns per page the texts it shows, in print order.
// The texts must be printed in a built-in font (their characters are written as they are) and must not contain parentheses.
func printedPages(t *testing.T, core *PDFGenerator) [][]printedText {
	t.Helper()

	core.GetPdf().SetCompression(false)
	var output bytes.Buffer
	if err := core.GetPdf().Output(&output); err != nil {
		t.Fatalf("render PDF: %v", err)
	}

	// the library writes the content stream of each page in page order; other streams hold no text
	var pages [][]printedText
	for _, stream := range strings.Split(output.String(), "endstream") {
		matches := textOperator.FindAllStringSubmatch(stream, -1)
		if len(matches) == 0 {
			continue
		}
		var texts []printedText
		for _, match := range matches {
			x, _ := strconv.ParseFloat(match[1], 64)
			y, _ := strconv.ParseFloat(match[2], 64)
			texts = append(texts, printedText{x: x, y: y, text: match[3]})
		}
		pages = append(pages, texts)
	}

	return pages
}

// printedTexts returns the texts of all pages, in print order.
func printedTexts(t *testing.T, core *PDFGenerator) []printedText {
	t.Helper()

	return slices.Concat(printedPages(t, core)...)
}

// textsOf returns the strings of texts, for failure messages.
func textsOf(texts []printedText) []string {
	var strs []string
	for _, text := range texts {
		strs = append(strs, text.text)
	}

	return strs
}

// pdfPositionTolerance is the rounding of a position the PDF library writes: 2 decimals in pt.
const pdfPositionTolerance = 0.006

// widthTolerance allows the rounding of the library's line split, which measures text in 1/1000 of the font size.
const widthTolerance = 0.01

// assertNear fails when got differs from want by more than tolerance.
func assertNear(t *testing.T, what string, got float64, want float64, tolerance float64) {
	t.Helper()

	if math.Abs(got-want) > tolerance {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// fontLineStep is the distance between two text lines of the given font size in pt, with the line gap of _defaultMetaData, in mm.
func fontLineStep(fontSize float64) float64 {
	return fontSize*mmPerPt + _defaultMetaData.FontGapY
}

func TestTextPrintFunctions_shortTextIsOneLineFlushAtTheCursor(t *testing.T) {
	for _, function := range textPrintFunctions {
		t.Run(function.name, func(t *testing.T) {
			core := testGenerator(t)
			core.SetFontSize(12)
			core.SetCursor(30, 40)
			width := core.ComputeStringLength("Test abc")

			function.print(core, "Test abc", "", "L")

			if err := core.GetError(); err != nil {
				t.Fatalf("%s() error = %v", function.name, err)
			}
			if function.lineEnds {
				assertCursor(t, core, 30, 40+fontLineStep(12))
			} else {
				// the cell around the text ends one cell margin behind it, so following text keeps a gap
				assertCursor(t, core, 30+width+core.GetPdf().GetCellMargin(), 40)
			}
			texts := printedTexts(t, core)
			if len(texts) != 1 || texts[0].text != "Test abc" {
				t.Fatalf("printed %q, want the one text %q", textsOf(texts), "Test abc")
			}
			assertNear(t, "text start x in mm", texts[0].x*mmPerPt, 30, pdfPositionTolerance*mmPerPt)
		})
	}
}

func TestTextPrintFunctions_emptyTextPrintsNothingAndSetsNoError(t *testing.T) {
	for _, function := range textPrintFunctions {
		t.Run(function.name, func(t *testing.T) {
			core := testGenerator(t)
			core.SetCursor(30, 40)

			function.print(core, "", "", "L")

			if err := core.GetError(); err != nil {
				t.Fatalf("%s() error = %v", function.name, err)
			}
			// an empty text is only logged; to move down a line, the caller uses NewLine
			assertCursor(t, core, 30, 40)
			if texts := printedTexts(t, core); len(texts) != 0 {
				t.Errorf("printed %q, want nothing", textsOf(texts))
			}
		})
	}
}

// assertWrappedLines checks lines printed from x, measured in the generator's current font: each line starts at x,
// is no wider than room, would have been too wide with the next line's first word, and the next line starts lineStep lower;
// together they hold the words of text. Positions and widths are in mm.
func assertWrappedLines(t *testing.T, core *PDFGenerator, lines []printedText, text string, x float64, room float64, lineStep float64) {
	t.Helper()

	if len(lines) < 2 {
		t.Fatalf("printed %d line(s) %q, want the text wrapped into several lines", len(lines), textsOf(lines))
	}

	var words []string
	for i, line := range lines {
		assertNear(t, "line "+strconv.Itoa(i)+" start x in mm", line.x*mmPerPt, x, pdfPositionTolerance*mmPerPt)
		if width := core.ComputeStringLength(line.text); width > room+widthTolerance {
			t.Errorf("line %d %q is %.2f mm wide, the room is %.2f mm", i, line.text, width, room)
		}
		if i+1 < len(lines) {
			nextWord := strings.Fields(lines[i+1].text)[0]
			if width := core.ComputeStringLength(line.text + " " + nextWord); width <= room-widthTolerance {
				t.Errorf("line %d %q leaves room for the next word %q (%.2f of %.2f mm)", i, line.text, nextWord, width, room)
			}
			assertNear(t, "line step in mm", (line.y-lines[i+1].y)*mmPerPt, lineStep, pdfPositionTolerance*mmPerPt)
		}
		words = append(words, strings.Fields(line.text)...)
	}

	if !slices.Equal(words, strings.Fields(text)) {
		t.Errorf("printed words %q, want %q", words, strings.Fields(text))
	}
}

func TestTextPrintFunctions_longTextWrapsIntoTheRoomUpToTheRightMargin(t *testing.T) {
	for _, function := range textPrintFunctions {
		t.Run(function.name, func(t *testing.T) {
			core := testGenerator(t)
			core.SetFontSize(12)
			core.SetCursor(30, 40)

			function.print(core, loremIpsum, "", "L")

			if err := core.GetError(); err != nil {
				t.Fatalf("%s() error = %v", function.name, err)
			}
			_, cursorY := core.GetCursor()
			lines := printedTexts(t, core)
			// the page is 210 mm wide, the right margin 1 mm
			assertWrappedLines(t, core, lines, loremIpsum, 30, 209-30, fontLineStep(12))
			if function.lineEnds {
				assertNear(t, "cursor y", cursorY, 40+float64(len(lines))*fontLineStep(12), 1e-9)
			} else {
				assertNear(t, "cursor y", cursorY, 40+float64(len(lines)-1)*fontLineStep(12), 1e-9)
			}
		})
	}
}

func TestTextPrintFunctions_lineBreaksStartNewLinesAtTheCursorX(t *testing.T) {
	for _, function := range textPrintFunctions {
		t.Run(function.name, func(t *testing.T) {
			core := testGenerator(t)
			core.SetFontSize(12)
			core.SetCursor(30, 40)

			// Windows and Unix line ends, leading spaces and an empty line
			function.print(core, "erste\r\n  zweite\n\ndritte", "", "L")

			if err := core.GetError(); err != nil {
				t.Fatalf("%s() error = %v", function.name, err)
			}
			texts := printedTexts(t, core)
			if len(texts) != 3 {
				t.Fatalf("printed %q, want the lines erste, zweite and dritte", textsOf(texts))
			}
			wantSteps := []float64{0, 1, 3} // dritte follows an empty line
			for i, want := range []string{"erste", "zweite", "dritte"} {
				if texts[i].text != want {
					t.Errorf("line %d = %q, want %q", i, texts[i].text, want)
				}
				assertNear(t, want+" start x in mm", texts[i].x*mmPerPt, 30, pdfPositionTolerance*mmPerPt)
				assertNear(t, want+" lines below the first", (texts[0].y-texts[i].y)*mmPerPt/fontLineStep(12), wantSteps[i], 0.01)
			}
		})
	}
}

func TestPrintPdfText_alignmentPutsTheTextEdgeOnTheAnchorInEveryUnit(t *testing.T) {
	units := []struct {
		unit      string
		ptPerUnit float64
		margin    float64
		anchor    float64
	}{
		{unit: "mm", ptPerUnit: 72 / 25.4, margin: 10, anchor: 100},
		{unit: "in", ptPerUnit: 72, margin: 0.5, anchor: 4},
	}
	aligns := []struct {
		align     string
		edgeShare float64 // the share of the text width left of the anchor
	}{
		{align: "L", edgeShare: 0},
		{align: "C", edgeShare: 0.5},
		{align: "R", edgeShare: 1},
	}

	for _, unit := range units {
		for _, align := range aligns {
			t.Run(unit.unit+"/"+align.align, func(t *testing.T) {
				data := _defaultMetaData
				data.Unit = unit.unit
				data.MarginLeft, data.MarginTop, data.MarginRight, data.MarginBottom = unit.margin, unit.margin, unit.margin, unit.margin
				core := generatorFor(t, data)
				core.SetFontSize(12)
				core.SetCursor(unit.anchor, 2*unit.margin)
				width := core.ComputeStringLength("Summe")

				core.PrintPdfText("Summe", "", align.align)

				if err := core.GetError(); err != nil {
					t.Fatalf("PrintPdfText() error = %v", err)
				}
				texts := printedTexts(t, core)
				if len(texts) != 1 {
					t.Fatalf("printed %q, want one text", textsOf(texts))
				}
				assertNear(t, "text start x", texts[0].x/unit.ptPerUnit, unit.anchor-align.edgeShare*width, pdfPositionTolerance/unit.ptPerUnit)
			})
		}
	}
}

// assertLinesInRoom checks that every printed line puts its share edgeShare of its width left of the anchor
// and lies inside [left, right], in mm.
func assertLinesInRoom(t *testing.T, core *PDFGenerator, lines []printedText, anchor float64, edgeShare float64, left float64, right float64) {
	t.Helper()

	if len(lines) < 2 {
		t.Fatalf("printed %d line(s) %q, want the text wrapped into several lines", len(lines), textsOf(lines))
	}
	for i, line := range lines {
		start := line.x * mmPerPt
		width := core.ComputeStringLength(line.text)
		assertNear(t, "line "+strconv.Itoa(i)+" anchor point x", start+edgeShare*width, anchor, pdfPositionTolerance*mmPerPt)
		if start < left-widthTolerance || start+width > right+widthTolerance {
			t.Errorf("line %d %q spans [%.2f, %.2f] mm, want inside [%.2f, %.2f]", i, line.text, start, start+width, left, right)
		}
	}
}

func TestPrintPdfText_wideRightAlignedTextWrapsIntoTheRoomLeftOfTheAnchor(t *testing.T) {
	core := testGenerator(t)
	core.SetFontSize(12)
	core.SetCursor(40, 50)

	core.PrintPdfText(loremIpsum, "", "R")

	if err := core.GetError(); err != nil {
		t.Fatalf("PrintPdfText() error = %v", err)
	}
	if x, _ := core.GetCursor(); x < 0 || x > 210 {
		t.Errorf("cursor x = %v, outside the page", x)
	}
	// the left margin is 1 mm
	assertLinesInRoom(t, core, printedTexts(t, core), 40, 1, 1, 40)
}

func TestPrintPdfText_centeredTextWrapsIntoTheRoomAroundTheAnchor(t *testing.T) {
	core := testGenerator(t)
	core.SetFontSize(12)
	core.SetCursor(41, 50)

	core.PrintPdfText(loremIpsum, "", "C")

	if err := core.GetError(); err != nil {
		t.Fatalf("PrintPdfText() error = %v", err)
	}
	// 40 mm to the left margin at 1 mm, so the text may reach from 1 to 81 mm
	assertLinesInRoom(t, core, printedTexts(t, core), 41, 0.5, 1, 81)
}

func TestTextPrintFunctions_noRoomAtTheCursorIsAnError(t *testing.T) {
	// the printable area of _defaultMetaData is [1, 209] mm
	positions := []struct {
		align string
		x     float64
	}{
		{align: "L", x: 209.5},
		{align: "R", x: 0.5},
		{align: "C", x: 0.5},
	}

	for _, function := range textPrintFunctions {
		for _, position := range positions {
			t.Run(function.name+"/"+position.align, func(t *testing.T) {
				core := testGenerator(t)
				core.SetUnsafeCursor(position.x, 40)

				function.print(core, "Summe", "", position.align)

				assertMessage(t, core.GetError(), function.name, "x "+strconv.FormatFloat(position.x, 'f', 2, 64), `"`+position.align+`"`, "[1.00, 209.00]", `(text "Summe")`)
			})
		}
	}
}

// imageOperator matches the placement the PDF library writes for an image: "q <width> 0 0 <height> <x> <y> cm /I<name> Do Q", in pt.
var imageOperator = regexp.MustCompile(`q ([\d.]+) 0 0 ([\d.]+) (-?[\d.]+) (-?[\d.]+) cm /I\w+ Do Q`)

func TestPlaceRegisteredImageOnPage_alignmentPutsTheImageEdgeOnTheCursor(t *testing.T) {
	aligns := []struct {
		align     string
		edgeShare float64 // the share of the image width left of the cursor
	}{
		{align: "L", edgeShare: 0},
		{align: "C", edgeShare: 0.5},
		{align: "R", edgeShare: 1},
	}

	for _, align := range aligns {
		t.Run(align.align, func(t *testing.T) {
			core := testGenerator(t)
			name := registeredTestImage(t, core)
			imageWidth, _ := core.GetRegisteredImageExtent(name)
			core.SetCursor(100, 50)

			core.PlaceRegisteredImageOnPage(name, align.align, 10)

			if err := core.GetError(); err != nil {
				t.Fatalf("PlaceRegisteredImageOnPage() error = %v", err)
			}
			core.GetPdf().SetCompression(false)
			var output bytes.Buffer
			if err := core.GetPdf().Output(&output); err != nil {
				t.Fatalf("render PDF: %v", err)
			}
			placement := imageOperator.FindStringSubmatch(output.String())
			if placement == nil {
				t.Fatalf("the PDF places no image")
			}
			x, _ := strconv.ParseFloat(placement[3], 64)
			assertNear(t, "image start x in mm", x*mmPerPt, 100-align.edgeShare*10*imageWidth, pdfPositionTolerance*mmPerPt)
		})
	}
}

func TestCountTextLines_isTheNumberOfLinesPrintLnPdfTextPrints(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		style string
		width float64
	}{
		{name: "short text", text: "Summe", width: 50},
		{name: "long text", text: loremIpsum, width: 50},
		{name: "long text in bold, measured in bold", text: loremIpsum, style: "b", width: 50},
		{name: "line breaks and an empty line", text: "erste\n\ndritte", width: 50},
		{name: "word wider than the width", text: "Donaudampfschifffahrtsgesellschaft", width: 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)
			core.SetFontSize(12)
			core.SetCursor(30, 40)

			got := core.CountTextLines(tt.text, tt.style, tt.width)

			if err := core.GetError(); err != nil {
				t.Fatalf("CountTextLines() error = %v", err)
			}
			assertCursor(t, core, 30, 40)
			core.PrintLnPdfText(tt.text, tt.style, "L", tt.width)
			// PrintLnPdfText ends one line below its last line
			_, y := core.GetCursor()
			if printed := (y - 40) / fontLineStep(12); math.Abs(printed-float64(got)) > 1e-9 {
				t.Errorf("CountTextLines() = %d, PrintLnPdfText printed %.2f lines", got, printed)
			}
		})
	}

	t.Run("empty text has no lines", func(t *testing.T) {
		core := testGenerator(t)

		if got := core.CountTextLines("", "", 50); got != 0 || core.GetError() != nil {
			t.Errorf("CountTextLines() = %d, error %v, want 0 and no error", got, core.GetError())
		}
	})

	t.Run("the current style stays", func(t *testing.T) {
		core := testGenerator(t)
		core.SetFontSize(12)
		before := core.ComputeStringLength("Summe")

		core.CountTextLines("Summe", "b", 50)

		if after := core.ComputeStringLength("Summe"); after != before {
			t.Errorf("string length after counting in bold = %v, want %v as before", after, before)
		}
	})

	invalid := []struct {
		name      string
		style     string
		width     float64
		wantParts []string
	}{
		{name: "zero width", width: 0, wantParts: []string{"CountTextLines: width must be greater than 0, got 0", `(text "Summe")`}},
		{name: "unknown style", style: "x", width: 50, wantParts: []string{"CountTextLines: styleStr", `"x"`, `(text "Summe")`}},
	}
	for _, tt := range invalid {
		t.Run(tt.name+" is an error", func(t *testing.T) {
			core := testGenerator(t)

			if got := core.CountTextLines("Summe", tt.style, tt.width); got != 0 {
				t.Errorf("CountTextLines() = %d, want 0", got)
			}
			assertMessage(t, core.GetError(), tt.wantParts...)
		})
	}
}

func TestGetLineStep_isTheDistanceNewLineMoves(t *testing.T) {
	for _, fontSize := range []float64{8, 10, 15} {
		core := testGenerator(t)
		core.SetFontSize(fontSize)
		core.SetFontGapY(0.5)
		core.SetCursor(30, 40)

		step := core.GetLineStep()
		core.NewLine(30)

		// one line of the font size (25.4/72 mm per pt) plus the line gap
		if _, y := core.GetCursor(); math.Abs(step-(fontSize*mmPerPt+0.5)) > 1e-9 || math.Abs(y-40-step) > 1e-9 {
			t.Errorf("at %g pt: GetLineStep() = %v, NewLine moved %v, want both %v", fontSize, step, y-40, fontSize*mmPerPt+0.5)
		}
	}
}

func TestTextPrintFunctions_maxWidthReplacesTheRoomToTheMargin(t *testing.T) {
	for _, function := range textPrintFunctions {
		t.Run(function.name+"/narrower than the room to the margin", func(t *testing.T) {
			core := testGenerator(t)
			core.SetFontSize(12)
			core.SetCursor(30, 40)

			function.print(core, loremIpsum, "", "L", 50)

			if err := core.GetError(); err != nil {
				t.Fatalf("%s() error = %v", function.name, err)
			}
			assertWrappedLines(t, core, printedTexts(t, core), loremIpsum, 30, 50, fontLineStep(12))
		})

		t.Run(function.name+"/wider than the room to the margin", func(t *testing.T) {
			data := _defaultMetaData
			data.MarginRight = 20 // the margin ends at 190 mm, the page at 210 mm
			core := generatorFor(t, data)
			core.SetFontSize(12)
			core.SetCursor(150, 40)
			const text = "Website-Relaunch 2023"
			if width := core.ComputeStringLength(text); width <= 40 || width > 55 {
				t.Fatalf("text is %.2f mm wide, want it wider than the 40 mm to the margin and at most 55 mm", width)
			}

			function.print(core, text, "", "L", 55)

			if err := core.GetError(); err != nil {
				t.Fatalf("%s() error = %v", function.name, err)
			}
			if texts := printedTexts(t, core); len(texts) != 1 || texts[0].text != text {
				t.Errorf("printed %q, want the one line %q", textsOf(texts), text)
			}
		})
	}
}

func TestTextPrintFunctions_invalidMaxWidthIsAnError(t *testing.T) {
	widths := []struct {
		name      string
		maxWidth  []float64
		wantParts []string
	}{
		{name: "zero", maxWidth: []float64{0}, wantParts: []string{"maxWidth must be greater than 0, got 0"}},
		{name: "negative", maxWidth: []float64{-5}, wantParts: []string{"maxWidth must be greater than 0, got -5"}},
		{name: "two values", maxWidth: []float64{50, 60}, wantParts: []string{"maxWidth takes one value, got 2"}},
	}

	for _, function := range textPrintFunctions {
		for _, width := range widths {
			t.Run(function.name+"/"+width.name, func(t *testing.T) {
				core := testGenerator(t)
				core.SetCursor(30, 40)

				function.print(core, "Summe", "", "L", width.maxWidth...)

				assertMessage(t, core.GetError(), append([]string{function.name + ": ", `(text "Summe")`}, width.wantParts...)...)
				assertCursor(t, core, 30, 40)
			})
		}
	}
}

func TestTextPrintFunctions_lineReachingOutsideThePageIsAnErrorAndPrintsNothing(t *testing.T) {
	// a maxWidth wider than the room lets a line reach past a page edge; the A4 page is [0, 210] mm wide
	sides := []struct {
		name  string
		align string
		x     float64
	}{
		{name: "right-aligned line starting left of the page", align: "R", x: 5},
		{name: "left-aligned line ending right of the page", align: "L", x: 205},
	}

	for _, function := range textPrintFunctions {
		for _, side := range sides {
			t.Run(function.name+"/"+side.name, func(t *testing.T) {
				core := testGenerator(t)
				core.SetFontSize(12)
				core.SetUnsafeCursor(side.x, 40)

				function.print(core, "Summe Summe", "", side.align, 30)

				assertMessage(t, core.GetError(), function.name+": ", "outside the page [0.00, 210.00]", `(text "Summe Summe")`)
				assertCursor(t, core, side.x, 40)
				// the PDF library renders no document with an error set
				core.GetPdf().ClearError()
				if texts := printedTexts(t, core); len(texts) != 0 {
					t.Errorf("printed %q, want nothing", textsOf(texts))
				}
			})
		}
	}
}

func TestWrapText(t *testing.T) {
	openSans := _defaultMetaData
	openSans.FontName = FontOpenSans
	fonts := []struct {
		name string
		data MetaData
		utf8 bool // a built-in font is no UTF-8 font: the PDF library measures its text byte by byte
	}{
		{name: "built-in font Arial", data: _defaultMetaData},
		{name: "OpenSans", data: openSans, utf8: true},
	}
	t.Chdir("..") // the OpenSans font files live in the repository root

	for _, font := range fonts {
		core := generatorFor(t, font.data)
		core.SetFontSize(12)
		core.GetPdf().SetFont(font.data.FontName, "", 12)

		t.Run(font.name+"/text without line breaks that fits stays one line", func(t *testing.T) {
			if got := core.wrapText("Summe 12,50", 100); !slices.Equal(got, []string{"Summe 12,50"}) {
				t.Errorf("wrapText() = %q, want one line", got)
			}
		})

		t.Run(font.name+"/empty text is one empty line", func(t *testing.T) {
			if got := core.wrapText("", 100); !slices.Equal(got, []string{""}) {
				t.Errorf("wrapText() = %q, want one empty line", got)
			}
		})

		t.Run(font.name+"/line breaks end lines and leading spaces are removed", func(t *testing.T) {
			want := []string{"erste", "zweite", "", "dritte"}
			if got := core.wrapText("erste\r\n  zweite\n\ndritte", 100); !slices.Equal(got, want) {
				t.Errorf("wrapText() = %q, want %q", got, want)
			}
		})

		texts := []struct {
			name string
			text string
		}{
			{name: "long text", text: loremIpsum},
		}
		if font.utf8 {
			texts = append(texts, struct{ name, text string }{name: "umlauts, sharp s and euro sign", text: "Größere Übergrößen für Maßanfertigungen kosten 12,50 € je Stück, äußerst günstige Öffnungszeiten"})
		}
		for _, text := range texts {
			t.Run(font.name+"/"+text.name+" fills each line up to the width", func(t *testing.T) {
				const width = 40

				lines := core.wrapText(text.text, width)

				if len(lines) < 2 {
					t.Fatalf("wrapText() = %q, want several lines", lines)
				}
				var words []string
				for i, line := range lines {
					if lineWidth := core.ComputeStringLength(line); lineWidth > width+widthTolerance {
						t.Errorf("line %d %q is %.2f mm wide, want at most %d", i, line, lineWidth, width)
					}
					if i+1 < len(lines) {
						next := line + " " + strings.Fields(lines[i+1])[0]
						if lineWidth := core.ComputeStringLength(next); lineWidth <= width-widthTolerance {
							t.Errorf("line %d %q leaves room for the next word (%.2f mm)", i, line, lineWidth)
						}
					}
					words = append(words, strings.Fields(line)...)
				}
				if !slices.Equal(words, strings.Fields(text.text)) {
					t.Errorf("words = %q, want %q", words, strings.Fields(text.text))
				}
			})
		}

		t.Run(font.name+"/word wider than the width is split into pieces that fit", func(t *testing.T) {
			const word = "Donaudampfschifffahrtsgesellschaftskapitaensmuetze"

			lines := core.wrapText(word, 20)

			if len(lines) < 2 || strings.Join(lines, "") != word {
				t.Fatalf("wrapText() = %q, want the word split over several lines", lines)
			}
			for i, line := range lines {
				if lineWidth := core.ComputeStringLength(line); lineWidth > 20+widthTolerance {
					t.Errorf("piece %d %q is %.2f mm wide, want at most 20", i, line, lineWidth)
				}
			}
		})
	}
}
