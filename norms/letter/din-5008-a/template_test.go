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
			pdfGen := newTestGenerator(t)

			MetaInfo(pdfGen, tt.data)

			err := pdfGen.GetError()
			if len(tt.wantParts) == 0 {
				if err != nil {
					t.Fatalf("MetaInfo() error = %v, want none", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("got no error, want one containing %q", tt.wantParts)
			}
			for _, part := range tt.wantParts {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q does not contain %q", err.Error(), part)
				}
			}
		})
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
