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

func newTestGenerator(t *testing.T) *PDFGenerator {
	t.Helper()

	core, err := NewPDFGenerator(_defaultMetaData, false, &_logger, func() {}, func(isLastPage bool) {})
	if err != nil {
		t.Fatalf("create generator: %v", err)
	}
	core.NewPage()

	return core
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
		// the font files live in the repository root, so from this package directory the font load fails in the PDF library
		{name: "font files not found", change: func(d *MetaData) { d.FontName = "OpenSans" }, wantParts: []string{"NewPDFGenerator: set up PDF with font", `"OpenSans"`, "OpenSans-Regular.ttf"}},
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
			core := newTestGenerator(t)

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

func TestRegisterMimeImageToPdf_errors(t *testing.T) {
	t.Run("download fails: wraps the HTTP client error", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		imageURL, _ := url.Parse(server.URL + "/logo.png")
		server.Close()
		core := newTestGenerator(t)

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
		core := newTestGenerator(t)

		core.RegisterMimeImageToPdf(imageURL)

		assertMessage(t, core.GetError(), "RegisterMimeImageToPdf", imageURL.String(), `"text/html; charset=utf-8"`)
	})
}

func TestPlaceRegisteredImageOnPage_invalidAlignNamesAlign(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatalf("encode test PNG: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes.Bytes())
	}))
	defer server.Close()
	imageURL, _ := url.Parse(server.URL + "/logo.png")
	core := newTestGenerator(t)
	name := core.RegisterMimeImageToPdf(imageURL)
	if err := core.GetError(); err != nil {
		t.Fatalf("register test image: %v", err)
	}

	core.PlaceRegisteredImageOnPage(name, "X", 1)

	err := core.GetError()
	assertMessage(t, err, "PlaceRegisteredImageOnPage", "alignStr", `"X"`, name)
	if err != nil && strings.Contains(err.Error(), "scale") {
		t.Errorf("error %q talks about the scale, but the alignment is wrong", err.Error())
	}
}
