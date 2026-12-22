package generator

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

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

// generatorFor returns a generator for data, without strict error handling, with its first page added.
func generatorFor(t *testing.T, data MetaData) *PDFGenerator {
	t.Helper()

	core, err := NewPDFGenerator(data, false, &_logger, func() {}, func(isLastPage bool) {})
	if err != nil {
		t.Fatalf("create generator: %v", err)
	}
	core.NewPage()

	return core
}

func testGenerator(t *testing.T) *PDFGenerator {
	t.Helper()

	return generatorFor(t, _defaultMetaData)
}

func TestNewPDFGenerator_errorNamesFunctionFieldAndValue(t *testing.T) {
	tests := []struct {
		name      string
		change    func(data *MetaData)
		wantParts []string
	}{
		{name: "negative FontGapY", change: func(d *MetaData) { d.FontGapY = -1.5 }, wantParts: []string{"NewPDFGenerator", "FontGapY", "-1.5"}},
		{name: "zero FontSize", change: func(d *MetaData) { d.FontSize = 0 }, wantParts: []string{"NewPDFGenerator", "FontSize", "greater than 0", "got 0"}},
		{name: "unknown Unit", change: func(d *MetaData) { d.Unit = "km" }, wantParts: []string{"NewPDFGenerator", "Unit", `"km"`}},
		{name: "negative MarginLeft", change: func(d *MetaData) { d.MarginLeft = -2 }, wantParts: []string{"NewPDFGenerator", "MarginLeft", "-2"}},
		{name: "negative MarginTop", change: func(d *MetaData) { d.MarginTop = -3 }, wantParts: []string{"NewPDFGenerator", "MarginTop", "-3"}},
		{name: "negative MarginRight", change: func(d *MetaData) { d.MarginRight = -4 }, wantParts: []string{"NewPDFGenerator", "MarginRight", "-4"}},
		{name: "negative MarginBottom", change: func(d *MetaData) { d.MarginBottom = -5 }, wantParts: []string{"NewPDFGenerator", "MarginBottom", "-5"}},
		{name: "negative DefaultLineWidth", change: func(d *MetaData) { d.DefaultLineWidth = -3 }, wantParts: []string{"NewPDFGenerator", "DefaultLineWidth", "-3"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := _defaultMetaData
			tt.change(&data)

			_, err := NewPDFGenerator(data, false, &_logger, func() {}, func(isLastPage bool) {})

			assertMessage(t, err, tt.wantParts...)
		})
	}
}

func TestGeneratorMethods_errorNamesFunctionAndValue(t *testing.T) {
	tests := []struct {
		name      string
		call      func(core *PDFGenerator)
		wantParts []string
		notParts  []string
	}{
		{name: "PrintPdfText invalid align", call: func(c *PDFGenerator) { c.PrintPdfText("Summe", "", "X") }, wantParts: []string{"PrintPdfText", `"X"`, `"Summe"`}},
		{name: "PrintLnPdfText invalid align", call: func(c *PDFGenerator) { c.PrintLnPdfText("Summe", "", "X") }, wantParts: []string{"PrintLnPdfText", `"X"`, `"Summe"`}},
		{name: "NewLine negative oldX", call: func(c *PDFGenerator) { c.NewLine(-0.5) }, wantParts: []string{"NewLine", "oldX", "-0.5"}},
		{name: "PreviousLine negative oldX", call: func(c *PDFGenerator) { c.PreviousLine(-0.5) }, wantParts: []string{"PreviousLine", "oldX", "-0.5"}},
		{name: "PrintPdfTextFormatted zero cellHeight", call: func(c *PDFGenerator) { c.PrintPdfTextFormatted("Pos", "", "LM", "", false, Color{}, 0, 10) }, wantParts: []string{"PrintPdfTextFormatted", "cellHeight", "got 0", `"Pos"`}},
		{name: "PrintPdfTextFormatted negative cellWidth names cellWidth", call: func(c *PDFGenerator) { c.PrintPdfTextFormatted("Pos", "", "LM", "", false, Color{}, 10, -1) }, wantParts: []string{"PrintPdfTextFormatted", "cellWidth", "-1"}, notParts: []string{"cellHeight"}},
		{name: "DrawLine x1 left of page", call: func(c *PDFGenerator) { c.DrawLine(-1, 10, 20, 10) }, wantParts: []string{"DrawLine", "x1 -1.00", "[0.00, 210.00]"}},
		{name: "DrawLine x2 right of page", call: func(c *PDFGenerator) { c.DrawLine(10, 10, 999, 10) }, wantParts: []string{"DrawLine", "x2 999.00", "[0.00, 210.00]"}},
		{name: "DrawLine y1 above page", call: func(c *PDFGenerator) { c.DrawLine(10, -1, 20, 10) }, wantParts: []string{"DrawLine", "y1 -1.00", "[0.00, 297.00]"}},
		{name: "DrawLine y2 below page", call: func(c *PDFGenerator) { c.DrawLine(10, 10, 20, 999) }, wantParts: []string{"DrawLine", "y2 999.00", "[0.00, 297.00]"}},
		{name: "PrintTableHeader cell count mismatch", call: func(c *PDFGenerator) {
			c.PrintTableHeader([]string{"a", "b"}, []float64{1, 2, 3}, []string{"LM", "LM", "LM"})
		}, wantParts: []string{"PrintTableHeader", "2", "3"}},
		{name: "PrintTableHeader alignment count mismatch", call: func(c *PDFGenerator) {
			c.PrintTableHeader([]string{"a", "b"}, []float64{1, 2}, []string{"LM"})
		}, wantParts: []string{"PrintTableHeader", "columnAlignStrings has 1", "columnWidth has 2"}},
		{name: "PrintTableBody row with more cells than columns", call: func(c *PDFGenerator) {
			c.PrintTableBody([][]string{{"a", "b"}, {"c", "d", "e"}}, []float64{1, 2}, []string{"LM", "LM"})
		}, wantParts: []string{"PrintTableBody", "row 1 has 3 cells", "2 columns"}},
		{name: "PrintTableBody row with fewer cells than columns", call: func(c *PDFGenerator) {
			c.PrintTableBody([][]string{{"a"}}, []float64{1, 2}, []string{"LM", "LM"})
		}, wantParts: []string{"PrintTableBody", "row 0 has 1 cells", "2 columns"}},
		{name: "PrintTableBody repeated header with fewer cells than columns", call: func(c *PDFGenerator) {
			c.PrintTableBody([][]string{{"a", "b"}}, []float64{1, 2}, []string{"LM", "LM"}, "Pos")
		}, wantParts: []string{"PrintTableBody", "header has 1 cells", "2 columns"}},
		{name: "PrintTableFooter row with more cells than columns", call: func(c *PDFGenerator) {
			c.PrintTableFooter([][]string{{"a", "b", "c"}}, []float64{1, 2}, []string{"LM", "LM"})
		}, wantParts: []string{"PrintTableFooter", "row 0 has 3 cells", "2 columns"}},
		{name: "PrintPdfTextFormatted unknown border letter", call: func(c *PDFGenerator) { c.PrintPdfTextFormatted("Pos", "", "LM", "TX", false, Color{}, 10, 10) }, wantParts: []string{"PrintPdfTextFormatted", "borderStr", `"TX"`, `"Pos"`}},
		{name: "PrintPdfTextFormatted full border mixed with sides", call: func(c *PDFGenerator) { c.PrintPdfTextFormatted("Pos", "", "LM", "1L", false, Color{}, 10, 10) }, wantParts: []string{"PrintPdfTextFormatted", "borderStr", `"1L"`}},
		{name: "PrintTableBody width/align mismatch", call: func(c *PDFGenerator) { c.PrintTableBody([][]string{{"a"}}, []float64{1, 2, 3}, []string{"LM", "LM"}) }, wantParts: []string{"PrintTableBody", "3", "2"}},
		{name: "PrintTableFooter width/align mismatch", call: func(c *PDFGenerator) { c.PrintTableFooter([][]string{{"a"}}, []float64{1, 2, 3}, []string{"LM", "LM"}) }, wantParts: []string{"PrintTableFooter", "3", "2"}},
		{name: "SetFontGapY negative names fontGapY", call: func(c *PDFGenerator) { c.SetFontGapY(-1.25) }, wantParts: []string{"SetFontGapY", "fontGapY", "-1.25"}, notParts: []string{"Text size"}},
		{name: "SetFontSize zero", call: func(c *PDFGenerator) { c.SetFontSize(0) }, wantParts: []string{"SetFontSize", "textSize", "got 0"}},
		{name: "SetCursor x left of margin", call: func(c *PDFGenerator) { c.SetCursor(0.5, 5) }, wantParts: []string{"SetCursor", "x 0.50", "[1.00, 209.00]"}},
		{name: "SetCursor y below printable area", call: func(c *PDFGenerator) { c.SetCursor(5, 400) }, wantParts: []string{"SetCursor", "y 400.00", "[1.00, 296.00]"}},
		{name: "SetUnsafeCursor x left of page", call: func(c *PDFGenerator) { c.SetUnsafeCursor(-3, 5) }, wantParts: []string{"SetUnsafeCursor", "x -3.00", "[0.00, 210.00]"}},
		{name: "SetUnsafeCursor y below page", call: func(c *PDFGenerator) { c.SetUnsafeCursor(5, 300) }, wantParts: []string{"SetUnsafeCursor", "y 300.00", "[0.00, 297.00]"}},
		{name: "PlaceRegisteredImageOnPage scale 0", call: func(c *PDFGenerator) { c.PlaceRegisteredImageOnPage("logo.png", "L", 0) }, wantParts: []string{"PlaceRegisteredImageOnPage", "scale", "logo.png"}},
		{name: "PlaceRegisteredImageOnPage unregistered image", call: func(c *PDFGenerator) { c.PlaceRegisteredImageOnPage("logo.png", "L", 1) }, wantParts: []string{"PlaceRegisteredImageOnPage", "logo.png", "not registered"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			core := testGenerator(t)

			tt.call(core)

			err := core.GetError()
			assertMessage(t, err, tt.wantParts...)
			for _, part := range tt.notParts {
				if err != nil && strings.Contains(err.Error(), part) {
					t.Errorf("error %q names %q, which is not the failing input", err.Error(), part)
				}
			}
		})
	}
}

// generatorState is what a generator method can change: cursor, page, font size and line gap.
type generatorState struct {
	x, y     float64
	page     int
	fontSize float64
	fontGapY float64
}

func stateOf(core *PDFGenerator) generatorState {
	x, y := core.GetCursor()
	return generatorState{x: x, y: y, page: core.GetCurrentPageNumber(), fontSize: core.GetFontSize(), fontGapY: core.GetFontGapY()}
}

func TestStrictErrorHandling_methodsChangeNothingOnceAnErrorIsSet(t *testing.T) {
	calls := []struct {
		name string
		call func(core *PDFGenerator)
	}{
		{name: "PrintPdfText", call: func(c *PDFGenerator) { c.PrintPdfText("Summe", "", "L") }},
		{name: "PrintLnPdfText", call: func(c *PDFGenerator) { c.PrintLnPdfText("Summe", "", "L") }},
		{name: "NewLine", call: func(c *PDFGenerator) { c.NewLine(5) }},
		{name: "PreviousLine", call: func(c *PDFGenerator) { c.PreviousLine(5) }},
		{name: "PrintPdfTextFormatted", call: func(c *PDFGenerator) { c.PrintPdfTextFormatted("Summe", "", "LM", "", false, Color{}, 10, 40) }},
		{name: "PrintTableHeader", call: func(c *PDFGenerator) { c.PrintTableHeader([]string{"Pos"}, []float64{20}, []string{"LM"}) }},
		{name: "PrintTableBody", call: func(c *PDFGenerator) { c.PrintTableBody([][]string{{"a"}}, []float64{20}, []string{"LM"}) }},
		{name: "PrintTableFooter", call: func(c *PDFGenerator) { c.PrintTableFooter([][]string{{"a"}}, []float64{20}, []string{"LM"}) }},
		{name: "SetFontGapY", call: func(c *PDFGenerator) { c.SetFontGapY(5) }},
		{name: "SetFontSize", call: func(c *PDFGenerator) { c.SetFontSize(20) }},
		{name: "SetCursor", call: func(c *PDFGenerator) { c.SetCursor(60, 60) }},
		{name: "SetUnsafeCursor", call: func(c *PDFGenerator) { c.SetUnsafeCursor(0.5, 0.5) }},
		{name: "GoToPage", call: func(c *PDFGenerator) { c.GoToPage(1) }},
	}

	// secondPageGenerator returns a generator on the second of two pages with the cursor at (50, 50)
	secondPageGenerator := func(t *testing.T, strict bool) *PDFGenerator {
		t.Helper()

		core, err := NewPDFGenerator(_defaultMetaData, strict, &_logger, func() {}, func(isLastPage bool) {})
		if err != nil {
			t.Fatalf("create generator: %v", err)
		}
		core.NewPage()
		core.NewPage()
		core.SetCursor(50, 50)

		return core
	}

	for _, tt := range calls {
		t.Run(tt.name+" changes the state without an error", func(t *testing.T) {
			core := secondPageGenerator(t, true)
			before := stateOf(core)

			tt.call(core)

			if err := core.GetError(); err != nil {
				t.Fatalf("error = %v, want none", err)
			}
			if stateOf(core) == before {
				t.Errorf("state %+v unchanged, so the call cannot show whether strict mode skips it", before)
			}
		})

		t.Run(tt.name+" is skipped after an error", func(t *testing.T) {
			core := secondPageGenerator(t, true)
			earlier := errors.New("earlier error")
			core.SetError(earlier)
			before := stateOf(core)

			tt.call(core)

			if after := stateOf(core); after != before {
				t.Errorf("state = %+v, want the state before the call %+v", after, before)
			}
			if err := core.GetError(); err != earlier {
				t.Errorf("error = %v, want the earlier error", err)
			}
		})
	}

	t.Run("RegisterMimeImageToPdf is skipped after an error", func(t *testing.T) {
		var downloads atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			downloads.Add(1)
			http.NotFound(w, r)
		}))
		defer server.Close()
		imageURL, _ := url.Parse(server.URL + "/logo.png")
		core := secondPageGenerator(t, true)
		core.SetError(errors.New("earlier error"))

		core.RegisterMimeImageToPdf(imageURL)

		if got := downloads.Load(); got != 0 {
			t.Errorf("image downloaded %d times, want 0", got)
		}
	})
}

func TestRegisterMimeImageToPdf_errors(t *testing.T) {
	t.Run("download fails: wraps the HTTP client error", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		imageURL, _ := url.Parse(server.URL + "/logo.png")
		server.Close()
		core := testGenerator(t)

		core.RegisterMimeImageToPdf(imageURL)

		err := core.GetError()
		assertMessage(t, err, "RegisterMimeImageToPdf: download image", imageURL.String())
		var urlErr *url.Error
		if !errors.As(err, &urlErr) {
			t.Errorf("error %q does not wrap the *url.Error of the HTTP client", err)
		}
	})

	t.Run("unsupported Content-Type: names image and Content-Type", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html></html>"))
		}))
		defer server.Close()
		imageURL, _ := url.Parse(server.URL + "/logo")
		core := testGenerator(t)

		core.RegisterMimeImageToPdf(imageURL)

		assertMessage(t, core.GetError(), "RegisterMimeImageToPdf", imageURL.String(), `"text/html; charset=utf-8"`)
	})
}

// registeredTestImage registers a 2 x 2 pixel PNG, served for the duration of the test, in core and returns its name.
func registeredTestImage(t *testing.T, core *PDFGenerator) string {
	t.Helper()

	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatalf("encode test PNG: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes.Bytes())
	}))
	t.Cleanup(server.Close)
	imageURL, _ := url.Parse(server.URL + "/logo.png")

	name := core.RegisterMimeImageToPdf(imageURL)
	if err := core.GetError(); err != nil {
		t.Fatalf("register test image: %v", err)
	}

	return name
}

func TestPlaceRegisteredImageOnPage_invalidAlignNamesAlign(t *testing.T) {
	core := testGenerator(t)
	name := registeredTestImage(t, core)

	core.PlaceRegisteredImageOnPage(name, "X", 1)

	err := core.GetError()
	assertMessage(t, err, "PlaceRegisteredImageOnPage", "alignStr", `"X"`, name)
	if err != nil && strings.Contains(err.Error(), "scale") {
		t.Errorf("error %q talks about the scale, but the alignment is wrong", err.Error())
	}
}
