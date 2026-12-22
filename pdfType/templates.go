package pdfType

import (
	"SimpleInvoice/generator"
)

// columnWidthsFromPercentages returns the width of each table column, given as a percentage of the generator's printable width.
func columnWidthsFromPercentages(pdfGen *generator.PDFGenerator, percentages []float64) []float64 {
	printableWidth := pdfGen.GetPrintableWidth()

	columnWidths := make([]float64, 0, len(percentages))
	for _, percentage := range percentages {
		columnWidths = append(columnWidths, percentage*printableWidth/100)
	}

	return columnWidths
}
