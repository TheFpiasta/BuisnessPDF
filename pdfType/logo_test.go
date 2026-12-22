package pdfType

import (
	"SimpleInvoice/config"
	"SimpleInvoice/generator"
	"bytes"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"github.com/rs/zerolog"
)

// logoDocument is an invoice or a delivery note built from its example, with the logo URL and scale set.
type logoDocument struct {
	name string // the document name the messages use
	new  func(t *testing.T, logoURL string, logoScale float64, items int) PdfType
}

// logoDocuments are the document types with a logo; items repeats the example items to that count, 0 keeps them.
var logoDocuments = []logoDocument{
	{name: "invoice", new: func(t *testing.T, logoURL string, logoScale float64, items int) PdfType {
		logger := zerolog.Nop()
		invoice := NewInvoice(&logger)
		invoice.data = loadExample[invoiceRequestData](t, "pdfType/pdfInvoiceExample.json")
		invoice.data.SenderInfo.MimeLogoUrl, invoice.data.SenderInfo.MimeLogoScale = logoURL, logoScale
		if items > 0 {
			invoice.data.InvoiceBody.InvoicedItems = slices.Repeat(invoice.data.InvoiceBody.InvoicedItems[:1], items)
		}
		return invoice
	}},
	{name: "delivery note", new: func(t *testing.T, logoURL string, logoScale float64, items int) PdfType {
		logger := zerolog.Nop()
		deliveryNote := NewDeliveryNode(&logger)
		deliveryNote.data = loadExample[deliveryNodeRequestData](t, "pdfType/pdfDeliveryNoteExample.json")
		deliveryNote.data.SenderInfo.MimeLogoUrl, deliveryNote.data.SenderInfo.MimeLogoScale = logoURL, logoScale
		if items > 0 {
			deliveryNote.data.DeliveryItems = slices.Repeat(deliveryNote.data.DeliveryItems[:1], items)
		}
		return deliveryNote
	}},
}

// testLogo is a PNG of 40 x 20 pixels.
func testLogo(t *testing.T) []byte {
	t.Helper()

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatalf("encode test logo: %v", err)
	}

	return encoded.Bytes()
}

// allowLogoURLs sets the allowed logo URL patterns for the duration of the test.
func allowLogoURLs(t *testing.T, patterns ...string) {
	t.Helper()

	previous := config.Logo.AllowedURLPatterns
	config.Logo.AllowedURLPatterns = patterns
	t.Cleanup(func() { config.Logo.AllowedURLPatterns = previous })
}

// logoHost serves handler for the duration of the test, allows exactly its logo URL and returns that URL.
func logoHost(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	logoURL := server.URL + "/logo.png"
	allowLogoURLs(t, regexp.QuoteMeta(logoURL))

	return logoURL
}

func TestGeneratePDF_logoThatCannotBeUsedIsAnsweredInItsGroupWithTheCauseOnlyInTheLog(t *testing.T) {
	t.Chdir("..") // the font files live in the repository root
	logo := testLogo(t)
	const notLoaded = "senderInfo.mimeLogoUrl: the logo could not be loaded"
	const notSupported = "senderInfo.mimeLogoUrl: the logo is not a supported image"
	const notAllowed = "senderInfo.mimeLogoUrl is not an allowed logo URL"
	serveLogo := func(<-chan struct{}) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(logo)
		}
	}

	tests := []struct {
		name          string
		handler       func(released <-chan struct{}) http.HandlerFunc
		maxBytes      int64
		otherPatterns bool // the allowed URL patterns hold only another host
		wantStatus    int
		wantMessage   string
		causePart     string // a part of the cause the log gets
	}{
		{name: "logo URL matches no allowed pattern", handler: serveLogo, otherPatterns: true, wantStatus: http.StatusBadRequest, wantMessage: notAllowed, causePart: "config.Logo.AllowedURLPatterns"},
		{name: "host serves GIF", handler: func(<-chan struct{}) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/gif")
				_, _ = w.Write([]byte("GIF89a"))
			}
		}, wantStatus: http.StatusUnprocessableEntity, wantMessage: notSupported, causePart: `"image/gif"`},
		{name: "host answers 404", handler: func(<-chan struct{}) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/png")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write(logo)
			}
		}, wantStatus: http.StatusBadGateway, wantMessage: notLoaded, causePart: "404"},
		{name: "host does not answer in time", handler: func(released <-chan struct{}) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) { <-released }
		}, wantStatus: http.StatusGatewayTimeout, wantMessage: notLoaded, causePart: "Client.Timeout"},
		{name: "host serves HTML", handler: func(<-chan struct{}) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte("<html></html>"))
			}
		}, wantStatus: http.StatusUnprocessableEntity, wantMessage: notSupported, causePart: `"text/html"`},
		{name: "logo larger than the limit", handler: serveLogo, maxBytes: 10, wantStatus: http.StatusUnprocessableEntity, wantMessage: notSupported, causePart: "larger than 10 bytes"},
	}

	for _, document := range logoDocuments {
		for _, tt := range tests {
			t.Run(document.name+", "+tt.name, func(t *testing.T) {
				previous := config.Logo
				config.Logo.DownloadTimeout = 200 * time.Millisecond
				if tt.maxBytes > 0 {
					config.Logo.MaxBytes = tt.maxBytes
				}
				t.Cleanup(func() { config.Logo = previous })
				released := make(chan struct{})
				logoURL := logoHost(t, tt.handler(released))
				t.Cleanup(func() { close(released) }) // runs before the server closes, which waits for its handlers
				if tt.otherPatterns {
					allowLogoURLs(t, `https://cdn\.example\.com/.*`)
				}

				pdf, err := document.new(t, logoURL, 0, 0).GeneratePDF()

				if pdf != nil {
					t.Errorf("got a PDF together with the error %v", err)
				}
				if want := "generate " + document.name + " PDF: "; err == nil || !strings.HasPrefix(err.Error(), want) || !strings.Contains(err.Error(), tt.causePart) {
					t.Fatalf("error %v, want one starting with %q and naming the cause %q", err, want, tt.causePart)
				}
				var requestError *RequestError
				if !errors.As(err, &requestError) {
					t.Fatalf("error %v is no *RequestError", err)
				}
				if requestError.Status != tt.wantStatus || requestError.ClientMessage != tt.wantMessage {
					t.Errorf("answer %d %q, want %d %q", requestError.Status, requestError.ClientMessage, tt.wantStatus, tt.wantMessage)
				}
				var imageError *generator.ImageError
				if !errors.As(requestError.Err, &imageError) {
					t.Errorf("cause %v is no *generator.ImageError, so the log misses the detail", requestError.Err)
				}
			})
		}
	}
}

// placedImageHeights returns the height in mm of every image the PDF places, in page order.
func placedImageHeights(t *testing.T, pdf *fpdf.Fpdf) []float64 {
	t.Helper()

	pdf.SetCompression(false)
	var output bytes.Buffer
	if err := pdf.Output(&output); err != nil {
		t.Fatalf("render PDF: %v", err)
	}

	// the placement the PDF library writes for an image: "q <width> 0 0 <height> <x> <y> cm /I<name> Do Q", in pt
	imageOperator := regexp.MustCompile(`q [\d.]+ 0 0 ([\d.]+) -?[\d.]+ -?[\d.]+ cm /I\w+ Do Q`)
	var heights []float64
	for _, match := range imageOperator.FindAllStringSubmatch(output.String(), -1) {
		height, _ := strconv.ParseFloat(match[1], 64)
		heights = append(heights, height*25.4/72)
	}

	return heights
}

func TestGeneratePDF_logoIsDownloadedOnceAndPlacedOnEveryPage(t *testing.T) {
	t.Chdir("..") // the font files live in the repository root
	logo := testLogo(t)

	for _, document := range logoDocuments {
		t.Run(document.name, func(t *testing.T) {
			var downloads atomic.Int32
			logoURL := logoHost(t, func(w http.ResponseWriter, r *http.Request) {
				downloads.Add(1)
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write(logo)
			})

			pdf, err := document.new(t, logoURL, 0, 60).GeneratePDF()

			if err != nil {
				t.Fatalf("GeneratePDF() error = %v", err)
			}
			pages := pdf.PageCount()
			if pages < 2 {
				t.Fatalf("the document has %d pages, want several", pages)
			}
			if got := downloads.Load(); got != 1 {
				t.Errorf("logo downloaded %d times for %d pages, want once", got, pages)
			}
			if placed := len(placedImageHeights(t, pdf)); placed != pages {
				t.Errorf("logo placed %d times on %d pages, want once per page", placed, pages)
			}
		})
	}
}

func TestGeneratePDF_logoScaleOfTheRequestScalesTheLogo(t *testing.T) {
	t.Chdir("..") // the font files live in the repository root
	logo := testLogo(t)
	logoURL := logoHost(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(logo)
	})

	// the 2:1 test logo takes the letterhead's full height of 22 mm
	for _, tt := range []struct{ logoScale, wantHeight float64 }{{logoScale: 0, wantHeight: 22}, {logoScale: 1, wantHeight: 22}, {logoScale: 0.5, wantHeight: 11}} {
		for _, document := range logoDocuments {
			t.Run(document.name+" "+strconv.FormatFloat(tt.logoScale, 'g', -1, 64), func(t *testing.T) {
				pdf, err := document.new(t, logoURL, tt.logoScale, 0).GeneratePDF()
				if err != nil {
					t.Fatalf("GeneratePDF() error = %v", err)
				}

				heights := placedImageHeights(t, pdf)

				const tolerance = 0.01 // the library writes sizes rounded to 0.01 pt
				if len(heights) != 1 || heights[0] < tt.wantHeight-tolerance || heights[0] > tt.wantHeight+tolerance {
					t.Errorf("logo heights %v mm, want one logo %g mm high", heights, tt.wantHeight)
				}
			})
		}
	}
}
