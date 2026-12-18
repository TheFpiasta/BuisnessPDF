package din5008a

import (
	"SimpleInvoice/generator"
	"errors"
	"github.com/rs/zerolog"
	"net/url"
	"strings"
	"testing"
)

func newTestGenerator(t *testing.T) *generator.PDFGenerator {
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
			pdfGen := newTestGenerator(t)

			_, err := Footer(func(maxFooterHeight float64) float64 { return tt.footerStartY }, pdfGen)

			if err == nil {
				t.Fatalf("got no error for footer start %g", tt.footerStartY)
			}
			for _, part := range tt.wantParts {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not contain %q", err.Error(), part)
				}
			}
		})
	}
}

func TestFooter_startInRangeGivesNoError(t *testing.T) {
	pdfGen := newTestGenerator(t)

	footerStartY, err := Footer(func(maxFooterHeight float64) float64 { return 280 }, pdfGen)

	if err != nil || footerStartY != 280 {
		t.Errorf("Footer() = %v, %v, want 280, nil", footerStartY, err)
	}
}

func TestMimeImageHeader_invalidURLNamesStepAndWrapsParseError(t *testing.T) {
	pdfGen := newTestGenerator(t)

	MimeImageHeader(pdfGen, "http://[::1")

	err := pdfGen.GetError()
	if err == nil || !strings.Contains(err.Error(), "MimeImageHeader: parse logo URL") || !strings.Contains(err.Error(), "http://[::1") {
		t.Fatalf("error %v does not name the step and the URL", err)
	}
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		t.Errorf("error %q does not wrap the *url.Error of url.Parse", err)
	}
}
