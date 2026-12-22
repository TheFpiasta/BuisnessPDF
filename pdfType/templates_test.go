package pdfType

import (
	"SimpleInvoice/generator"
	"math"
	"testing"

	"github.com/rs/zerolog"
)

func TestColumnWidthsFromPercentages_shareThePrintableWidth(t *testing.T) {
	logger := zerolog.Nop()
	// A4 portrait, 25 mm left and 20 mm right margin: 165 mm printable width
	pdfGen, err := generator.NewPDFGenerator(generator.MetaData{FontName: "Arial", FontSize: 10, MarginLeft: 25, MarginRight: 20, Unit: "mm"}, false, &logger, func() {}, func(isLastPage bool) {})
	if err != nil {
		t.Fatalf("create generator: %v", err)
	}

	tests := []struct {
		name        string
		percentages []float64
		want        []float64
	}{
		{name: "one column", percentages: []float64{100}, want: []float64{165}},
		{name: "the invoice columns", percentages: []float64{6, 10, 10, 54, 8, 12}, want: []float64{9.9, 16.5, 16.5, 89.1, 13.2, 19.8}},
		{name: "three thirds", percentages: []float64{33.33, 33.33, 33.34}, want: []float64{54.9945, 54.9945, 55.011}},
		{name: "no columns", percentages: nil, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := columnWidthsFromPercentages(pdfGen, tt.percentages)

			if len(got) != len(tt.want) {
				t.Fatalf("columnWidthsFromPercentages() = %v, want %v", got, tt.want)
			}
			for i := range got {
				// fpdf's A4 is 595.28 pt, 210.0016 mm
				if math.Abs(got[i]-tt.want[i]) > 0.01 {
					t.Errorf("column %d = %v mm, want %v mm", i, got[i], tt.want[i])
				}
			}
		})
	}
}
