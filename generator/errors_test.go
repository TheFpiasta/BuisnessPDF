package generator

import (
	"SimpleInvoice/config"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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

// pngImage returns a PNG of width x height pixels.
func pngImage(t *testing.T, width int, height int) []byte {
	t.Helper()

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatalf("encode test PNG: %v", err)
	}

	return encoded.Bytes()
}

// allowImageURLs sets the allowed image URL patterns for the duration of the test.
func allowImageURLs(t *testing.T, patterns ...string) {
	t.Helper()

	previous := config.Logo.AllowedURLPatterns
	config.Logo.AllowedURLPatterns = patterns
	t.Cleanup(func() { config.Logo.AllowedURLPatterns = previous })
}

// imageServer serves handler for the duration of the test, allows every image URL and returns the URL of its image.
func imageServer(t *testing.T, handler http.HandlerFunc) *url.URL {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	imageURL, _ := url.Parse(server.URL + "/logo.png")
	allowImageURLs(t, ".*")

	return imageURL
}

// serving returns a handler that answers with status, the Content-Type contentType (none when it is empty) and body.
func serving(status int, contentType string, body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if contentType == "" {
			w.Header()["Content-Type"] = nil // no Content-Type, also not a sniffed one
		} else {
			w.Header().Set("Content-Type", contentType)
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}
}

// setLogoLimits sets the logo download timeout and maximum size for the duration of the test.
func setLogoLimits(t *testing.T, timeout time.Duration, maxBytes int64) {
	t.Helper()

	previous := config.Logo
	config.Logo.DownloadTimeout, config.Logo.MaxBytes = timeout, maxBytes
	t.Cleanup(func() { config.Logo = previous })
}

// assertImageNotRegistered fails when RegisterMimeImageToPdf returned a name, when the image counts as registered,
// or when the error is not an *ImageError for imageURL with reason want whose message names the function and contains causePart.
func assertImageNotRegistered(t *testing.T, core *PDFGenerator, name string, imageURL *url.URL, want ImageErrorReason, causePart string) {
	t.Helper()

	if name != "" {
		t.Errorf("RegisterMimeImageToPdf() = %q, want no name for an image that is not registered", name)
	}
	if core.ImageIsRegistered(imageURL.String()) {
		t.Errorf("ImageIsRegistered(%q) = true for an image that failed", imageURL)
	}
	err := core.GetError()
	assertMessage(t, err, "RegisterMimeImageToPdf", imageURL.String(), causePart)
	var imageError *ImageError
	if !errors.As(err, &imageError) {
		t.Fatalf("error %v is no *ImageError", err)
	}
	if imageError.Reason != want || imageError.URL != imageURL.String() {
		t.Errorf("ImageError reason %d for %q, want reason %d for %q", imageError.Reason, imageError.URL, want, imageURL)
	}
}

func TestRegisterMimeImageToPdf_failedDownloadIsAnImageErrorAndRegistersNothing(t *testing.T) {
	validPNG := pngImage(t, 2, 2)
	var gifData bytes.Buffer
	if err := gif.Encode(&gifData, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatalf("encode GIF: %v", err)
	}
	validGIF := gifData.Bytes()

	tests := []struct {
		name       string
		handler    http.HandlerFunc
		wantReason ImageErrorReason
		causePart  string // a part of the cause the log gets
	}{
		{name: "404 with a valid image is not loaded", handler: serving(http.StatusNotFound, "image/png", validPNG), wantReason: ImageNotLoaded, causePart: "404"},
		{name: "500 is not loaded", handler: serving(http.StatusInternalServerError, "image/png", validPNG), wantReason: ImageNotLoaded, causePart: "500"},
		{name: "redirect without a target is not loaded", handler: serving(http.StatusFound, "image/png", validPNG), wantReason: ImageNotLoaded, causePart: "302"},
		{name: "no Content-Type is not supported", handler: serving(http.StatusOK, "", validPNG), wantReason: ImageNotSupported, causePart: "Content-Type"},
		{name: "204 without body and Content-Type is not supported", handler: serving(http.StatusNoContent, "", nil), wantReason: ImageNotSupported, causePart: "Content-Type"},
		{name: "HTML is not supported", handler: serving(http.StatusOK, "text/html; charset=utf-8", []byte("<html></html>")), wantReason: ImageNotSupported, causePart: `"text/html; charset=utf-8"`},
		{name: "SVG is not supported", handler: serving(http.StatusOK, "image/svg+xml", []byte("<svg/>")), wantReason: ImageNotSupported, causePart: `"image/svg+xml"`},
		{name: "image/png that is no PNG is not supported", handler: serving(http.StatusOK, "image/png", []byte("<html></html>")), wantReason: ImageNotSupported, causePart: "PNG"},
		{name: "image/jpeg holding a PNG is not supported", handler: serving(http.StatusOK, "image/jpeg", validPNG), wantReason: ImageNotSupported, causePart: "JPEG"},
		{name: "GIF is not supported", handler: serving(http.StatusOK, "image/gif", validGIF), wantReason: ImageNotSupported, causePart: `"image/gif"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			imageURL := imageServer(t, tt.handler)
			core := testGenerator(t)

			name := core.RegisterMimeImageToPdf(imageURL)

			assertImageNotRegistered(t, core, name, imageURL, tt.wantReason, tt.causePart)
		})
	}

	t.Run("unreachable host is not loaded and keeps the HTTP client error", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		imageURL, _ := url.Parse(server.URL + "/logo.png")
		server.Close()
		allowImageURLs(t, ".*")
		core := testGenerator(t)

		name := core.RegisterMimeImageToPdf(imageURL)

		assertImageNotRegistered(t, core, name, imageURL, ImageNotLoaded, "connection refused")
		var urlErr *url.Error
		if !errors.As(core.GetError(), &urlErr) {
			t.Errorf("error %q does not wrap the *url.Error of the HTTP client", core.GetError())
		}
	})
}

func TestRegisterMimeImageToPdf_hostSlowerThanTheDownloadTimeoutTimesOut(t *testing.T) {
	validPNG := pngImage(t, 2, 2)
	tests := []struct {
		name    string
		handler func(released <-chan struct{}) http.HandlerFunc
	}{
		{name: "no answer", handler: func(released <-chan struct{}) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) { <-released }
		}},
		{name: "headers, then the body stalls", handler: func(released <-chan struct{}) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Content-Length", strconv.Itoa(len(validPNG)))
				_, _ = w.Write(validPNG[:10])
				w.(http.Flusher).Flush()
				<-released
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const timeout = 200 * time.Millisecond
			setLogoLimits(t, timeout, config.Logo.MaxBytes)
			released := make(chan struct{})
			imageURL := imageServer(t, tt.handler(released))
			t.Cleanup(func() { close(released) }) // runs before the server closes, which waits for its handlers
			core := testGenerator(t)

			start := time.Now()
			name := core.RegisterMimeImageToPdf(imageURL)

			if elapsed := time.Since(start); elapsed > 10*timeout {
				t.Errorf("RegisterMimeImageToPdf() returned after %v, want about the timeout of %v", elapsed, timeout)
			}
			assertImageNotRegistered(t, core, name, imageURL, ImageTimedOut, "Client.Timeout")
		})
	}
}

func TestRegisterMimeImageToPdf_imageOverTheSizeLimitIsNotSupported(t *testing.T) {
	validPNG := pngImage(t, 2, 2)
	size := int64(len(validPNG))

	t.Run("exactly the limit is registered", func(t *testing.T) {
		setLogoLimits(t, config.Logo.DownloadTimeout, size)
		imageURL := imageServer(t, serving(http.StatusOK, "image/png", validPNG))
		core := testGenerator(t)

		name := core.RegisterMimeImageToPdf(imageURL)

		if err := core.GetError(); err != nil || name != imageURL.String() || !core.ImageIsRegistered(name) {
			t.Errorf("RegisterMimeImageToPdf() = %q with error %v, want %q registered", name, err, imageURL)
		}
	})

	t.Run("one byte over the limit is not supported", func(t *testing.T) {
		setLogoLimits(t, config.Logo.DownloadTimeout, size-1)
		imageURL := imageServer(t, serving(http.StatusOK, "image/png", validPNG))
		core := testGenerator(t)

		name := core.RegisterMimeImageToPdf(imageURL)

		assertImageNotRegistered(t, core, name, imageURL, ImageNotSupported, fmt.Sprintf("larger than %d bytes", size-1))
	})
}

func TestRegisterMimeImageToPdf_supportedContentTypesRegisterTheImage(t *testing.T) {
	const width, height = 4, 3
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	var pngData, jpegData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	if err := jpeg.Encode(&jpegData, img, nil); err != nil {
		t.Fatalf("encode JPEG: %v", err)
	}

	tests := []struct {
		contentType string
		body        []byte
	}{
		{contentType: "image/png", body: pngData.Bytes()},
		{contentType: "IMAGE/PNG", body: pngData.Bytes()},
		{contentType: "image/png; charset=binary", body: pngData.Bytes()},
		{contentType: "image/jpeg", body: jpegData.Bytes()},
		{contentType: "image/jpg", body: jpegData.Bytes()},
		{contentType: "Image/JPEG; quality=high", body: jpegData.Bytes()},
	}

	for _, tt := range tests {
		t.Run(tt.contentType, func(t *testing.T) {
			imageURL := imageServer(t, serving(http.StatusOK, tt.contentType, tt.body))
			core := testGenerator(t)

			name := core.RegisterMimeImageToPdf(imageURL)

			if err := core.GetError(); err != nil {
				t.Fatalf("RegisterMimeImageToPdf() error = %v", err)
			}
			if name != imageURL.String() || !core.ImageIsRegistered(name) {
				t.Fatalf("RegisterMimeImageToPdf() = %q, registered %t, want %q registered", name, core.ImageIsRegistered(name), imageURL)
			}
			// the library reads an image without resolution information at 72 dpi: one pixel is one pt
			w, h := core.GetRegisteredImageExtent(name)
			assertNear(t, "image width in mm", w, width*mmPerPt, 1e-9)
			assertNear(t, "image height in mm", h, height*mmPerPt, 1e-9)
		})
	}
}

// closeTrackingBody serves its reader and records whether it was closed.
type closeTrackingBody struct {
	io.Reader
	closed *atomic.Bool
}

func (b closeTrackingBody) Close() error {
	b.closed.Store(true)
	return nil
}

// roundTripFunc is an http.RoundTripper that answers every request with its function.
type roundTripFunc func(request *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func TestRegisterMimeImageToPdf_closesTheResponseBodyOnEveryPath(t *testing.T) {
	validPNG := pngImage(t, 2, 2)
	tests := []struct {
		name        string
		status      int
		contentType string
		body        []byte
		maxBytes    int64
	}{
		{name: "registered image", status: http.StatusOK, contentType: "image/png", body: validPNG, maxBytes: 1 << 20},
		{name: "status 404", status: http.StatusNotFound, contentType: "image/png", body: validPNG, maxBytes: 1 << 20},
		{name: "unsupported Content-Type", status: http.StatusOK, contentType: "text/html", body: []byte("<html></html>"), maxBytes: 1 << 20},
		{name: "image over the size limit", status: http.StatusOK, contentType: "image/png", body: validPNG, maxBytes: 4},
		{name: "data that is no image", status: http.StatusOK, contentType: "image/png", body: []byte("no image"), maxBytes: 1 << 20},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLogoLimits(t, config.Logo.DownloadTimeout, tt.maxBytes)
			var closed atomic.Bool
			previous := http.DefaultTransport
			http.DefaultTransport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: tt.status,
					Status:     http.StatusText(tt.status),
					Header:     http.Header{"Content-Type": {tt.contentType}},
					Body:       closeTrackingBody{Reader: bytes.NewReader(tt.body), closed: &closed},
					Request:    request,
				}, nil
			})
			t.Cleanup(func() { http.DefaultTransport = previous })
			imageURL, _ := url.Parse("https://cdn.example.com/logo.png")
			allowImageURLs(t, ".*")
			core := testGenerator(t)

			core.RegisterMimeImageToPdf(imageURL)

			if !closed.Load() {
				t.Errorf("the response body was not closed")
			}
		})
	}
}

func TestRegisterMimeImageToPdf_withoutStrictErrorHandlingDownloadsNothingOnceAnErrorIsSet(t *testing.T) {
	var downloads atomic.Int32
	imageURL := imageServer(t, func(w http.ResponseWriter, r *http.Request) {
		downloads.Add(1)
		serving(http.StatusOK, "image/png", pngImage(t, 2, 2))(w, r)
	})
	core := testGenerator(t)
	earlier := errors.New("earlier error")
	core.SetError(earlier)

	name := core.RegisterMimeImageToPdf(imageURL)

	if got := downloads.Load(); got != 0 {
		t.Errorf("image downloaded %d times, want 0", got)
	}
	if name != "" || core.ImageIsRegistered(imageURL.String()) {
		t.Errorf("RegisterMimeImageToPdf() = %q, registered %t, want nothing registered", name, core.ImageIsRegistered(imageURL.String()))
	}
	if err := core.GetError(); err != earlier {
		t.Errorf("error = %v, want the earlier error", err)
	}
}

// countingImageServer serves validPNG for the duration of the test, counts its requests and returns the URL of its image.
func countingImageServer(t *testing.T, validPNG []byte, requests *atomic.Int32) *url.URL {
	t.Helper()

	return imageServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		serving(http.StatusOK, "image/png", validPNG)(w, r)
	})
}

func TestRegisterMimeImageToPdf_urlMatchingNoAllowedPatternIsNotAllowedAndNotRequested(t *testing.T) {
	validPNG := pngImage(t, 2, 2)
	tests := []struct {
		name     string
		patterns func(imageURL *url.URL) []string
	}{
		{name: "empty list allows no URL", patterns: func(*url.URL) []string { return nil }},
		{name: "pattern of another host", patterns: func(*url.URL) []string { return []string{`https://cdn\.example\.com/.*`} }},
		{name: "pattern matching only the start of the URL", patterns: func(u *url.URL) []string { return []string{regexp.QuoteMeta(u.Scheme + "://" + u.Host)} }},
		{name: "pattern matching only the host inside the URL", patterns: func(u *url.URL) []string { return []string{regexp.QuoteMeta(u.Hostname())} }},
		{name: "pattern of the URL with another path", patterns: func(u *url.URL) []string {
			return []string{regexp.QuoteMeta(u.Scheme+"://"+u.Host) + "/other/.*"}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			imageURL := countingImageServer(t, validPNG, &requests)
			allowImageURLs(t, tt.patterns(imageURL)...)
			core := testGenerator(t)

			name := core.RegisterMimeImageToPdf(imageURL)

			assertImageNotRegistered(t, core, name, imageURL, ImageNotAllowed, "config.Logo.AllowedURLPatterns")
			if got := requests.Load(); got != 0 {
				t.Errorf("the image host got %d requests, want none", got)
			}
		})
	}
}

func TestRegisterMimeImageToPdf_urlMatchingAnAllowedPatternIsRegistered(t *testing.T) {
	validPNG := pngImage(t, 2, 2)
	tests := []struct {
		name     string
		patterns func(imageURL *url.URL) []string
	}{
		{name: "every URL", patterns: func(*url.URL) []string { return []string{".*"} }},
		{name: "exactly the URL", patterns: func(u *url.URL) []string { return []string{regexp.QuoteMeta(u.String())} }},
		{name: "every path of the host", patterns: func(u *url.URL) []string { return []string{regexp.QuoteMeta(u.Scheme+"://"+u.Host) + "/.*"} }},
		{name: "second pattern of the list", patterns: func(u *url.URL) []string {
			return []string{`https://cdn\.example\.com/.*`, regexp.QuoteMeta(u.String())}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			imageURL := countingImageServer(t, validPNG, &requests)
			allowImageURLs(t, tt.patterns(imageURL)...)
			core := testGenerator(t)

			name := core.RegisterMimeImageToPdf(imageURL)

			if err := core.GetError(); err != nil || name != imageURL.String() || !core.ImageIsRegistered(name) {
				t.Errorf("RegisterMimeImageToPdf() = %q with error %v, want %q registered", name, err, imageURL)
			}
		})
	}
}

func TestRegisterMimeImageToPdf_redirectIsCheckedAgainstTheAllowedPatterns(t *testing.T) {
	validPNG := pngImage(t, 2, 2)
	// redirecting serves the image under /logo.png and redirects /start to target
	redirecting := func(t *testing.T, requests *atomic.Int32) *url.URL {
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			if r.URL.Path == "/loop" {
				http.Redirect(w, r, server.URL+"/loop", http.StatusFound)
				return
			}
			serving(http.StatusOK, "image/png", validPNG)(w, r)
		}))
		t.Cleanup(server.Close)
		serverURL, _ := url.Parse(server.URL)
		return serverURL
	}

	t.Run("redirect to a URL matching no pattern is not loaded and not requested", func(t *testing.T) {
		var targetRequests, startRequests atomic.Int32
		target := redirecting(t, &targetRequests)
		start := imageServer(t, func(w http.ResponseWriter, r *http.Request) {
			startRequests.Add(1)
			http.Redirect(w, r, target.String()+"/logo.png", http.StatusFound)
		})
		allowImageURLs(t, regexp.QuoteMeta(start.String()))
		core := testGenerator(t)

		name := core.RegisterMimeImageToPdf(start)

		assertImageNotRegistered(t, core, name, start, ImageNotLoaded, "is not allowed")
		if startRequests.Load() != 1 || targetRequests.Load() != 0 {
			t.Errorf("start got %d requests and target %d, want 1 and 0", startRequests.Load(), targetRequests.Load())
		}
	})

	t.Run("redirect to a URL matching a pattern is registered", func(t *testing.T) {
		var targetRequests atomic.Int32
		target := redirecting(t, &targetRequests)
		start := imageServer(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.String()+"/logo.png", http.StatusFound)
		})
		allowImageURLs(t, regexp.QuoteMeta(start.String()), regexp.QuoteMeta(target.String())+"/.*")
		core := testGenerator(t)

		name := core.RegisterMimeImageToPdf(start)

		if err := core.GetError(); err != nil || !core.ImageIsRegistered(name) {
			t.Errorf("RegisterMimeImageToPdf() = %q with error %v, want it registered", name, err)
		}
	})

	t.Run("redirect loop stops after 10 redirects", func(t *testing.T) {
		var requests atomic.Int32
		target := redirecting(t, &requests)
		loop, _ := url.Parse(target.String() + "/loop")
		allowImageURLs(t, ".*")
		core := testGenerator(t)

		name := core.RegisterMimeImageToPdf(loop)

		assertImageNotRegistered(t, core, name, loop, ImageNotLoaded, "stopped after 10 redirects")
		if got := requests.Load(); got != 10 {
			t.Errorf("the host got %d requests, want 10", got)
		}
	})
}

func TestRegisterMimeImageToPdf_invalidAllowedPatternIsAServerFaultNamingIt(t *testing.T) {
	var requests atomic.Int32
	imageURL := countingImageServer(t, pngImage(t, 2, 2), &requests)
	allowImageURLs(t, ".*", "logo(")
	core := testGenerator(t)

	name := core.RegisterMimeImageToPdf(imageURL)

	if name != "" || core.ImageIsRegistered(imageURL.String()) {
		t.Errorf("RegisterMimeImageToPdf() = %q, want nothing registered", name)
	}
	err := core.GetError()
	assertMessage(t, err, "RegisterMimeImageToPdf", `config.Logo.AllowedURLPatterns[1] "logo("`, "missing closing )")
	var imageError *ImageError
	if errors.As(err, &imageError) {
		t.Errorf("error %v is an *ImageError, want a fault of the configuration", err)
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("the image host got %d requests, want none", got)
	}
}

func TestGetRegisteredImageExtent_imageThatIsNotRegisteredIsAnErrorNamingIt(t *testing.T) {
	core := testGenerator(t)

	w, h := core.GetRegisteredImageExtent("https://cdn.example.com/logo.png")

	if w != 0 || h != 0 {
		t.Errorf("GetRegisteredImageExtent() = %g, %g, want 0, 0", w, h)
	}
	assertMessage(t, core.GetError(), "GetRegisteredImageExtent", "https://cdn.example.com/logo.png", "not registered")
}

func TestPlaceRegisteredImageOnPage_scaleThatIsNoPositiveNumberIsAnErrorNamingIt(t *testing.T) {
	for _, scale := range []float64{0, -0.5, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			core := testGenerator(t)
			name := registeredTestImage(t, core)

			core.PlaceRegisteredImageOnPage(name, "L", scale)

			assertMessage(t, core.GetError(), "PlaceRegisteredImageOnPage", "scale", fmt.Sprintf("got %g", scale), name)
		})
	}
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
	allowImageURLs(t, ".*")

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
