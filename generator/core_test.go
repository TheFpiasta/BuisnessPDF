package generator

import (
	"SimpleInvoice/config"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rs/zerolog"
)

var _logger = zerolog.New(zerolog.ConsoleWriter{Out: os.Stdout}).Level(zerolog.DebugLevel).With().Timestamp().Logger()

func TestNewPDFGenerator(t *testing.T) {
	if _, err := NewPDFGenerator(_defaultMetaData, false, &_logger, func() {}, func(isLastPage bool) {}); err != nil {
		t.Errorf("NewPDFGenerator() error = %v, want none", err)
	}
}

func TestNewPDFGenerator_pageSizeAndOrientation(t *testing.T) {
	tests := []struct {
		name                  string
		pageSize, orientation string
		wantWidth, wantHeight float64 // in pt
	}{
		// fpdf rounds A4 to 595.28 x 841.89 pt; ISO A4 is 210 x 297 mm, 595.276 x 841.890 pt
		{name: "empty means A4 portrait", wantWidth: 595.28, wantHeight: 841.89},
		{name: "US Letter portrait", pageSize: "Letter", orientation: "P", wantWidth: 612, wantHeight: 792},
		{name: "US Letter landscape", pageSize: "letter", orientation: "Landscape", wantWidth: 792, wantHeight: 612},
		{name: "A4 landscape", pageSize: "A4", orientation: "L", wantWidth: 841.89, wantHeight: 595.28},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := _defaultMetaData
			data.Unit = "pt"
			data.PageSize = tt.pageSize
			data.Orientation = tt.orientation
			core := generatorFor(t, data)

			if width, height := core.GetPdf().GetPageSize(); width != tt.wantWidth || height != tt.wantHeight {
				t.Errorf("page size = %v x %v pt, want %v x %v pt", width, height, tt.wantWidth, tt.wantHeight)
			}
		})
	}
}

func TestNewPDFGenerator_unknownPageSizeOrOrientationNamesBoth(t *testing.T) {
	tests := []struct {
		name                  string
		pageSize, orientation string
		wantParts             []string
	}{
		{name: "unknown page size", pageSize: "B9", wantParts: []string{"NewPDFGenerator", `page size "B9"`, "unknown page size b9"}},
		{name: "unknown orientation", orientation: "X", wantParts: []string{"NewPDFGenerator", `orientation "X"`, "incorrect orientation: x"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := _defaultMetaData
			data.PageSize = tt.pageSize
			data.Orientation = tt.orientation

			_, err := NewPDFGenerator(data, false, &_logger, func() {}, func(isLastPage bool) {})

			assertMessage(t, err, tt.wantParts...)
		})
	}
}

// setFontDirectory sets the configured font directory for the duration of the test.
func setFontDirectory(t *testing.T, directory string) {
	t.Helper()

	previous := config.Pdf.FontDirectory
	config.Pdf.FontDirectory = directory
	t.Cleanup(func() { config.Pdf.FontDirectory = previous })
}

func TestNewPDFGenerator_loadsOpenSansFromTheConfiguredFontDirectory(t *testing.T) {
	// the working directory stays the package directory, which has no fonts directory
	fontDirectory, err := filepath.Abs(filepath.Join("..", "fonts"))
	if err != nil {
		t.Fatalf("resolve font directory: %v", err)
	}
	setFontDirectory(t, fontDirectory)
	data := _defaultMetaData
	data.FontName = FontOpenSans

	_, err = NewPDFGenerator(data, false, &_logger, func() {}, func(isLastPage bool) {})

	if err != nil {
		t.Fatalf("NewPDFGenerator() error = %v, want the fonts loaded from %s", err, fontDirectory)
	}
}

func TestNewPDFGenerator_missingFontDirectoryNamesTheFontPath(t *testing.T) {
	missingDirectory := filepath.Join(t.TempDir(), "no-fonts")
	setFontDirectory(t, missingDirectory)
	data := _defaultMetaData
	data.FontName = FontOpenSans

	_, err := NewPDFGenerator(data, false, &_logger, func() {}, func(isLastPage bool) {})

	assertMessage(t, err, `NewPDFGenerator: set up PDF with font "OpenSans"`, filepath.Join(missingDirectory, "OpenSans-Regular.ttf"))
}

// tableRowHeight is the height of one table row for _defaultMetaData:
// the text height of the font size (1 pt = 25.4/72 mm) plus the line gap above and below the text.
const tableRowHeight = 1*25.4/72 + 2*1.0

// assertCursor fails when the cursor is not at (wantX, wantY), allowing float rounding only.
func assertCursor(t *testing.T, core *PDFGenerator, wantX float64, wantY float64) {
	t.Helper()

	const epsilon = 1e-9
	if x, y := core.GetCursor(); math.Abs(x-wantX) > epsilon || math.Abs(y-wantY) > epsilon {
		t.Errorf("cursor = (%v, %v), want (%v, %v)", x, y, wantX, wantY)
	}
}

func TestPDFGenerator_DrawLine(t *testing.T) {
	tests := []struct {
		name           string
		x1, y1, x2, y2 float64
	}{
		{name: "line inside the page", x1: 25, y1: 100, x2: 190, y2: 100},
		{name: "diagonal across the whole A4 page", x1: 0, y1: 0, x2: 210, y2: 297},
		{name: "point on the page origin", x1: 0, y1: 0, x2: 0, y2: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)
			startX, startY := core.GetCursor()

			core.DrawLine(tt.x1, tt.y1, tt.x2, tt.y2)

			if err := core.GetError(); err != nil {
				t.Fatalf("DrawLine() error = %v", err)
			}
			assertCursor(t, core, startX, startY)
		})
	}
}

func TestPDFGenerator_NewLine(t *testing.T) {
	type args struct {
		oldX float64
	}
	tests := []struct {
		name     string
		fontSize float64
		args     args
		wantErr  bool
	}{
		{
			name:     "default",
			fontSize: _defaultMetaData.FontSize,
			args:     args{oldX: 15.3},
			wantErr:  false,
		},
		{
			name:     "font size * 3.14159",
			fontSize: _defaultMetaData.FontSize * 3.14159,
			args:     args{oldX: 15.3},
			wantErr:  false,
		},
		{
			name:     "too small old x",
			fontSize: _defaultMetaData.FontSize,
			args:     args{oldX: -0.1},
			wantErr:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := _defaultMetaData
			data.FontSize = tt.fontSize
			core := generatorFor(t, data)

			_, lineHeight := core.pdf.GetFontSize()
			wantNewY := data.FontGapY + core.pdf.GetY() + lineHeight
			wantX := tt.args.oldX

			core.NewLine(tt.args.oldX)
			if core.pdf.Err() != tt.wantErr {
				t.Errorf("NewLine() error = %v, wantErr %v", core.pdf.Err(), tt.wantErr)
				return
			} else if core.pdf.Err() {
				wantNewY = core.pdf.GetY()
				wantX = core.pdf.GetX()
			}

			if x, y := core.pdf.GetXY(); x != wantX || y != wantNewY {
				t.Errorf("NewLine() got x y = %v %v, want %v %v", x, y, tt.args.oldX, wantNewY)
			}
		})
	}
}

func TestPDFGenerator_lineMovesAtTheMargins(t *testing.T) {
	// in pt a line is exactly as tall as the font size: 8 pt text plus a 2 pt gap is a 10 pt line step
	data := _defaultMetaData
	data.Unit = "pt"
	data.FontSize = 8
	data.FontGapY = 2
	data.MarginTop = 10

	t.Run("PreviousLine onto the top margin is allowed", func(t *testing.T) {
		core := generatorFor(t, data)
		core.SetCursor(30, 20)

		core.PreviousLine(30)

		if err := core.GetError(); err != nil {
			t.Fatalf("PreviousLine() error = %v", err)
		}
		assertCursor(t, core, 30, 10)
	})

	t.Run("PreviousLine above the top margin is an error and keeps the cursor", func(t *testing.T) {
		core := generatorFor(t, data)
		core.SetCursor(30, 19.5)

		core.PreviousLine(30)

		assertMessage(t, core.GetError(), "PreviousLine", "y 9.50", "top margin 10.00")
		assertCursor(t, core, 30, 19.5)
	})

	t.Run("PreviousLine from near the page top does not wrap to the page bottom", func(t *testing.T) {
		core := generatorFor(t, data)
		core.SetUnsafeCursor(30, 2)

		core.PreviousLine(30)

		assertMessage(t, core.GetError(), "PreviousLine", "y -8.00")
		assertCursor(t, core, 30, 2)
	})

	t.Run("NewLine below the bottom margin is no error, the next print breaks the page", func(t *testing.T) {
		core := generatorFor(t, data)
		_, pageHeight := core.GetPdf().GetPageSize()
		core.SetUnsafeCursor(30, pageHeight-5)

		core.NewLine(30)

		if err := core.GetError(); err != nil {
			t.Fatalf("NewLine() error = %v", err)
		}
		assertCursor(t, core, 30, pageHeight+5)
	})

	t.Run("NewLine from above the top margin is no error", func(t *testing.T) {
		core := generatorFor(t, data)
		core.SetUnsafeCursor(30, 0)

		core.NewLine(30)

		if err := core.GetError(); err != nil {
			t.Fatalf("NewLine() error = %v", err)
		}
		assertCursor(t, core, 30, 10)
	})
}

func TestPDFGenerator_PrintLnPdfText(t *testing.T) {
	type args struct {
		text     string
		styleStr string
		alignStr string
	}

	tests := []struct {
		name    string
		data    MetaData
		args    args
		wantErr bool
	}{
		{
			name: "normal print",
			data: _defaultMetaData,
			args: args{
				text:     "Test abc",
				styleStr: "b",
				alignStr: "L",
			},
			wantErr: false,
		},
		{
			name: "no text",
			data: _defaultMetaData,
			args: args{
				text:     "Test abc",
				styleStr: "b",
				alignStr: "L",
			},
			wantErr: true,
		},
		{
			name: "long text",
			data: _defaultMetaData,
			args: args{
				text: "Lorem ipsum dolor sit amet, consetetur sadipscing elitr, " +
					"sed diam nonumy eirmod tempor invidunt ut labore et dolore magna aliquyam erat, " +
					"sed diam voluptua. At vero eos et accusam et justo duo dolores et ea rebum. " +
					"Stet clita kasd gubergren, no sea takimata sanctus est Lorem ipsum dolor sit amet.",
				styleStr: "b",
				alignStr: "L",
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, err := NewPDFGenerator(tt.data, false, &_logger, func() {}, func(isLastPage bool) {})
			if err != nil {
				t.Errorf("init core error\n%s", err.Error())
				return
			}

			wantX, wantY := core.pdf.GetXY()
			_, lineHeight := core.pdf.GetFontSize()
			wantY += lineHeight + core.data.FontGapY

			core.PrintLnPdfText(tt.args.text, tt.args.styleStr, tt.args.alignStr)
			if core.GetError() != nil && !tt.wantErr {
				t.Error(err.Error())
				return
			}

			gotX, gotY := core.pdf.GetXY()

			if wantX != gotX || wantY != gotY {
				t.Errorf("PrintLnPdfText() got x y = %v %v, want %v %v", gotX, gotY, wantX, wantY)
			}
		})
	}
}

func TestPDFGenerator_PrintPdfText(t *testing.T) {
	type args struct {
		text     string
		styleStr string
		alignStr string
	}

	tests := []struct {
		name    string
		data    MetaData
		args    args
		wantErr bool
	}{
		{
			name: "normal print",
			data: _defaultMetaData,
			args: args{
				text:     "Test abc",
				styleStr: "b",
				alignStr: "L",
			},
			wantErr: false,
		},
		{
			name: "no text",
			data: _defaultMetaData,
			args: args{
				text:     "Test abc",
				styleStr: "b",
				alignStr: "L",
			},
			wantErr: true,
		},
		{
			name: "long text",
			data: _defaultMetaData,
			args: args{
				text: "Lorem ipsum dolor sit amet, consetetur sadipscing elitr, " +
					"sed diam nonumy eirmod tempor invidunt ut labore et dolore magna aliquyam erat, " +
					"sed diam voluptua. At vero eos et accusam et justo duo dolores et ea rebum. " +
					"Stet clita kasd gubergren, no sea takimata sanctus est Lorem ipsum dolor sit amet.",
				styleStr: "b",
				alignStr: "L",
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, err := NewPDFGenerator(tt.data, false, &_logger, func() {}, func(isLastPage bool) {})
			if err != nil {
				t.Errorf("init core error\n%s", err.Error())
				return
			}

			currentX, currentY := core.pdf.GetXY()

			core.PrintPdfText(tt.args.text, tt.args.styleStr, tt.args.alignStr)
			if core.GetError() != nil && !tt.wantErr {
				t.Error(err.Error())
				return
			}

			gotX, gotY := core.pdf.GetXY()

			if currentX >= gotX || currentY != gotY {
				t.Errorf("PrintLnPdfText() got x y = %v %v, want x > %v and y = %v", gotX, gotY, currentX, currentY)
			}
		})
	}
}

func TestPDFGenerator_PrintPdfTextFormatted(t *testing.T) {
	type args struct {
		text            string
		styleStr        string
		alignStr        string
		borderStr       string
		fill            bool
		backgroundColor Color
		cellHeight      float64
		cellWidth       float64
	}
	tests := []struct {
		name    string
		data    MetaData
		args    args
		wantErr bool
	}{
		{
			name: "normal print",
			data: _defaultMetaData,
			args: args{
				text:            "Test abc",
				styleStr:        "b",
				alignStr:        "L",
				borderStr:       "1",
				fill:            false,
				backgroundColor: Color{0, 0, 58},
				cellHeight:      60,
				cellWidth:       100,
			},
			wantErr: false,
		},
		{
			name: "no text",
			data: _defaultMetaData,
			args: args{
				text:            "Test abc",
				styleStr:        "b",
				alignStr:        "L",
				borderStr:       "",
				fill:            false,
				backgroundColor: Color{100, 100, 100},
				cellHeight:      10,
				cellWidth:       10,
			},
			wantErr: false,
		},
		{
			name: "long text",
			data: _defaultMetaData,
			args: args{
				text: "Lorem ipsum dolor sit amet, consetetur sadipscing elitr, " +
					"sed diam nonumy eirmod tempor invidunt ut labore et dolore magna aliquyam erat, " +
					"sed diam voluptua. At vero eos et accusam et justo duo dolores et ea rebum. " +
					"Stet clita kasd gubergren, no sea takimata sanctus est Lorem ipsum dolor sit amet.",
				styleStr:        "b",
				alignStr:        "L",
				borderStr:       "L",
				fill:            true,
				backgroundColor: Color{30, 48, 64},
				cellHeight:      80,
				cellWidth:       90,
			},
			wantErr: false,
		},
		{
			name: "lower-case border letters",
			data: _defaultMetaData,
			args: args{
				text:            "Test",
				styleStr:        "",
				alignStr:        "LM",
				borderStr:       "tb",
				fill:            false,
				backgroundColor: Color{30, 48, 64},
				cellHeight:      10,
				cellWidth:       40,
			},
			wantErr: false,
		},
		{
			name: "wrong cellHeight",
			data: _defaultMetaData,
			args: args{
				text:            "Test",
				styleStr:        "",
				alignStr:        "",
				borderStr:       "",
				fill:            false,
				backgroundColor: Color{30, 48, 64},
				cellHeight:      0,
				cellWidth:       90,
			},
			wantErr: true,
		},
		{
			name: "wrong cellWidth",
			data: _defaultMetaData,
			args: args{
				text:            "Test",
				styleStr:        "",
				alignStr:        "",
				borderStr:       "",
				fill:            false,
				backgroundColor: Color{30, 48, 64},
				cellHeight:      10,
				cellWidth:       0,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core, err := NewPDFGenerator(tt.data, false, &_logger, func() {}, func(isLastPage bool) {})
			if err != nil {
				t.Errorf("init core error\n%s", err.Error())
				return
			}

			wantX, wantY := core.pdf.GetXY()
			wantX += tt.args.cellWidth

			core.PrintPdfTextFormatted(tt.args.text, tt.args.styleStr, tt.args.alignStr, tt.args.borderStr, tt.args.fill, tt.args.backgroundColor, tt.args.cellHeight, tt.args.cellWidth)
			if core.GetError() != nil && !tt.wantErr {
				t.Error(err.Error())
				return
			}

			if core.GetError() != nil && tt.wantErr {
				return
			}

			gotX, gotY := core.pdf.GetXY()

			if wantX != gotX || wantY != gotY {
				t.Errorf("PrintLnPdfText() got x y = %v %v, want %v %v", gotX, gotY, wantX, wantY)
			}
		})
	}
}

func TestPDFGenerator_PrintTableBody(t *testing.T) {
	widths := []float64{20, 30}
	aligns := []string{"LM", "RM"}

	tests := []struct {
		name      string
		cells     [][]string
		wantLines int // total text lines of all rows; each row is as tall as its cell with the most lines
	}{
		{name: "no rows", cells: nil, wantLines: 0},
		{name: "one single-line row", cells: [][]string{{"a", "b"}}, wantLines: 1},
		{name: "two single-line rows", cells: [][]string{{"a", "b"}, {"c", "d"}}, wantLines: 2},
		{name: "a three-line cell makes its row three lines tall", cells: [][]string{{"a", "b"}, {"c\nd\ne", "f"}}, wantLines: 4},
		{name: "umlauts and euro sign", cells: [][]string{{"Größe", "12,50 €"}}, wantLines: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)
			startX, startY := core.GetCursor()

			core.PrintTableBody(tt.cells, widths, aligns)

			if err := core.GetError(); err != nil {
				t.Fatalf("PrintTableBody() error = %v", err)
			}
			assertCursor(t, core, startX, startY+float64(tt.wantLines)*tableRowHeight)
		})
	}
}

func TestPDFGenerator_PrintTableFooter(t *testing.T) {
	widths := []float64{60, 25, 15}
	aligns := []string{"LM", "LM", "RM"}

	tests := []struct {
		name  string
		cells [][]string
	}{
		{name: "only the total row", cells: [][]string{{"", "Gesamtbetrag", "10,00€"}}},
		{name: "subtotal, tax and total rows", cells: [][]string{{"", "Zwischensumme", "8,40€"}, {"", "19%", "1,60€"}, {"", "Gesamtbetrag", "10,00€"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)
			startX, startY := core.GetCursor()

			core.PrintTableFooter(tt.cells, widths, aligns)

			if err := core.GetError(); err != nil {
				t.Fatalf("PrintTableFooter() error = %v", err)
			}
			assertCursor(t, core, startX, startY+float64(len(tt.cells))*tableRowHeight)
		})
	}
}

func TestPDFGenerator_PrintTableHeader(t *testing.T) {
	tests := []struct {
		name   string
		cells  []string
		widths []float64
		aligns []string
	}{
		{name: "one column", cells: []string{"Pos"}, widths: []float64{20}, aligns: []string{"LM"}},
		{name: "three columns", cells: []string{"Pos", "Beschreibung", "Netto"}, widths: []float64{10, 50, 20}, aligns: []string{"LM", "LM", "RM"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)
			startX, startY := core.GetCursor()

			core.PrintTableHeader(tt.cells, tt.widths, tt.aligns)

			if err := core.GetError(); err != nil {
				t.Fatalf("PrintTableHeader() error = %v", err)
			}
			assertCursor(t, core, startX, startY+tableRowHeight)
		})
	}
}

func TestExtractLinesFromText(t *testing.T) {
	tests := []struct {
		name          string
		text          string
		wantTextLines []string
	}{
		{name: "default", text: "Hi\nFrom \nThe\n Test \n !!!1!11\n", wantTextLines: []string{"Hi", "From ", "The", "Test ", "!!!1!11", ""}},
		{name: "nothing to do", text: "", wantTextLines: []string{""}},
		{name: "only \\n", text: "\n", wantTextLines: []string{"", ""}},
		{name: "Windows line ends", text: "Zeile 1\r\n  Zeile 2\r\n", wantTextLines: []string{"Zeile 1", "Zeile 2", ""}},
		{name: "Windows and Unix line ends mixed", text: "a\nb\r\nc", wantTextLines: []string{"a", "b", "c"}},
		{name: "only spaces are removed, a leading tab stays", text: "\t a", wantTextLines: []string{"\t a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if gotTextLines := extractLinesFromText(tt.text); !slices.Equal(gotTextLines, tt.wantTextLines) {
				t.Errorf("extractLinesFromText(%q) = %q, want %q", tt.text, gotTextLines, tt.wantTextLines)
			}
		})
	}
}

func TestPDFGenerator_printTableBodyRow(t *testing.T) {
	tests := []struct {
		name           string
		extractedLines [][]string
		currentLine    int
		maxItems       int
	}{
		{name: "first line of a single-line row", extractedLines: [][]string{{"a"}, {"b"}}, currentLine: 0, maxItems: 1},
		{name: "middle line of a three-line row", extractedLines: [][]string{{"a", "b", "c"}, {"d"}}, currentLine: 1, maxItems: 3},
		{name: "line beyond a shorter cell prints the cell empty", extractedLines: [][]string{{"a", "b", "c"}, {"d"}}, currentLine: 2, maxItems: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)
			const referenceX, rowHeight = 5.0, 4.0
			core.SetCursor(30, 40)

			core.printTableBodyRow(tt.extractedLines, tt.currentLine, tt.maxItems, []string{"LM", "LM"}, rowHeight, []float64{20, 30}, referenceX)

			if err := core.GetError(); err != nil {
				t.Fatalf("printTableBodyRow() error = %v", err)
			}
			assertCursor(t, core, referenceX, 40+rowHeight)
		})
	}
}
