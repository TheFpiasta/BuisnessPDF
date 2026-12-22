package generator

import (
	"codeberg.org/go-pdf/fpdf"
	"fmt"
)

// GetPdf returns the full PDF.
//
// Usually used at the end of all manipulations.
func (core *PDFGenerator) GetPdf() *fpdf.Fpdf {
	return core.pdf
}

// GetError returns the internal PDF error; this will be nil if no error has occurred.
func (core *PDFGenerator) GetError() error {
	return core.pdf.Error()
}

// SetError sets the internal PDF error. An error that is already set is kept; the new one is then dropped.
func (core *PDFGenerator) SetError(err error) {
	if core.skipOnError() {
		return
	}

	core.pdf.SetError(err)
}

// GetFontName returns the font family specified in NewPDFGenerator().
func (core *PDFGenerator) GetFontName() string {
	return core.data.FontName
}

// GetMarginLeft returns the specified left margin in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) GetMarginLeft() float64 {
	return core.data.MarginLeft
}

// GetMarginTop returns the specified top margin in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) GetMarginTop() float64 {
	return core.data.MarginTop
}

// GetMarginRight returns the specified right margin in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) GetMarginRight() float64 {
	return core.data.MarginRight
}

// GetMarginBottom returns the specified bottom margin in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) GetMarginBottom() float64 {
	return core.data.MarginBottom
}

// GetFontGapY returns the specified gap between two lines in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) GetFontGapY() float64 {
	return core.data.FontGapY
}

// SetFontGapY change the gap between two lines in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) SetFontGapY(fontGapY float64) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if fontGapY < 0 {
		core.pdf.SetError(fmt.Errorf("SetFontGapY: fontGapY must not be negative, got %g", fontGapY))
		return
	}
	// <--

	core.data.FontGapY = fontGapY
}

// GetFontSize returns the current font size in points.
func (core *PDFGenerator) GetFontSize() float64 {
	size, _ := core.pdf.GetFontSize()
	return size
}

// SetFontSize changes the font size, in points. The new size applies at once:
// to the next print, to line moves (NewLine, PreviousLine), table row heights and ComputeStringLength.
func (core *PDFGenerator) SetFontSize(textSize float64) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if textSize <= 0 {
		core.pdf.SetError(fmt.Errorf("SetFontSize: textSize must be greater than 0, got %g", textSize))
		return
	}
	// <--

	core.pdf.SetFontSize(textSize)
}

// GetLineStep returns the distance NewLine and PreviousLine move: one line of the current font size plus the line gap,
// in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) GetLineStep() float64 {
	_, lineHeight := core.pdf.GetFontSize()
	return lineHeight + core.data.FontGapY
}

// GetCursor returns the abscissa (x) and ordinate (y) cursor point
func (core *PDFGenerator) GetCursor() (x float64, y float64) {
	return core.pdf.GetXY()
}

// SetCursor set manual the abscissa (x) and ordinate (y) reference point
// in the unit of measure specified in NewPDFGenerator() for the next operation.
// The position must be inside the writing area, restricted by the defined margins in NewPDFGenerator()
func (core *PDFGenerator) SetCursor(x float64, y float64) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	left, right, top, bottom := core.printableArea()

	if x < left || x > right {
		core.pdf.SetError(fmt.Errorf("SetCursor: x %.2f is outside the printable area [%.2f, %.2f]", x, left, right))
		return
	}

	if y < top || y > bottom {
		core.pdf.SetError(fmt.Errorf("SetCursor: y %.2f is outside the printable area [%.2f, %.2f]", y, top, bottom))
		return
	}
	// <--

	core.pdf.SetXY(x, y)
}

// printableArea returns the edges of the area inside the margins, in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) printableArea() (left float64, right float64, top float64, bottom float64) {
	pageWidth, pageHeight := core.pdf.GetPageSize()
	return core.data.MarginLeft, pageWidth - core.data.MarginRight, core.data.MarginTop, pageHeight - core.data.MarginBottom
}

// GetPrintableWidth returns the width between the left and the right margin, in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) GetPrintableWidth() float64 {
	left, right, _, _ := core.printableArea()
	return right - left
}

// SetUnsafeCursor set manual the abscissa (x) and ordinate (y) reference point
// in the unit of measure specified in NewPDFGenerator() for the next operation.
// The position must be inside the page area, restricted by the page size.
func (core *PDFGenerator) SetUnsafeCursor(x float64, y float64) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	pageWidth, pageHeight := core.pdf.GetPageSize()
	if !core.checkInPage("SetUnsafeCursor", "x", x, pageWidth) || !core.checkInPage("SetUnsafeCursor", "y", y, pageHeight) {
		return
	}
	// <--

	core.pdf.SetXY(x, y)
}

// GetRegisteredImageExtent returns the width and height of the registered image imageNameStr (see RegisterMimeImageToPdf),
// in the unit of measure specified in NewPDFGenerator(). An image that is not registered sets an error and returns 0, 0.
func (core *PDFGenerator) GetRegisteredImageExtent(imageNameStr string) (w float64, h float64) {
	if !core.ImageIsRegistered(imageNameStr) {
		core.pdf.SetError(fmt.Errorf("GetRegisteredImageExtent: image %s is not registered", imageNameStr))
		return 0, 0
	}

	return core.pdf.GetImageInfo(imageNameStr).Extent()
}

// ImageIsRegistered reports whether the PDF holds the image imageNameStr (see RegisterMimeImageToPdf).
func (core *PDFGenerator) ImageIsRegistered(imageNameStr string) bool {
	return core.pdf.GetImageInfo(imageNameStr) != nil
}

// GetCurrentPageNumber returns the number of the page the generator prints on, counted from 1.
func (core *PDFGenerator) GetCurrentPageNumber() int {
	return core.pdf.PageNo()
}

// GetTotalNumber returns the number of pages of the document, on whichever page the generator stands.
func (core *PDFGenerator) GetTotalNumber() int {
	return core.pdf.PageCount()
}

// GoToPage makes page pageNumber, counted from 1, the page the generator prints on.
// A page outside the document is an error and keeps the current page.
func (core *PDFGenerator) GoToPage(pageNumber int) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if pages := core.pdf.PageCount(); pageNumber < 1 || pageNumber > pages {
		core.pdf.SetError(fmt.Errorf("GoToPage: page %d is outside the document's pages [1, %d]", pageNumber, pages))
		return
	}
	// <--

	core.pdf.SetPage(pageNumber)
}
