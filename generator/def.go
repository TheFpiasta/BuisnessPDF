package generator

import (
	"codeberg.org/go-pdf/fpdf"
	"github.com/rs/zerolog"
	"net/url"
)

// PDFGenerator is a light-way PDF document generator witch simplify and enhanced [codeberg.org/go-pdf/fpdf].
// The implemented methods focused primary on creating easy clean invoices or B2B letters.
type PDFGenerator struct {
	pdf                  *fpdf.Fpdf
	data                 MetaData
	strictErrorHandling  bool
	logger               *zerolog.Logger
	registeredImageTypes map[string]string
}

// MetaData sums all necessary inputs for NewPDFGenerator().
//
// FontName defines the font family used to print character strings. Built-in families (case insensitive):
//
//	"Courier" for fixed-width,
//	"Helvetica" or "Arial" for sans serif,
//	"Times" for serif,
//	"Symbol" or "ZapfDingbats" for symbolic.
//
// FontOpenSans ("OpenSans", exactly in this case) selects the TrueType OpenSans fonts with UTF-8 support.
//
// FontGapY defines the gap between two text lines in the Unit of measure. It must not be negative.
//
// FontSize defines the start font size in points. It must be greater than 0.
//
// MarginLeft, MarginTop, MarginRight and MarginBottom define the page margins in the Unit of measure.
// They must not be negative. On top of the bottom margin is the footer section.
//
// Unit specifies the unit of length used in size parameters for elements other than fonts,
// which are always measured in points. Specify
//
//	"pt" for point,
//	"mm" for millimeter,
//	"cm" for centimeter, or
//	"in" for inch.
//
// PageSize specifies the paper size: "A1" to "A8", "Letter", "Legal" or "Tabloid" (case insensitive).
// Empty means "A4".
//
// Orientation specifies the page orientation: "P" or "Portrait", "L" or "Landscape" (case insensitive).
// Empty means "P".
//
// DefaultLineWidth defines the width of the lines DrawLine draws, in the Unit of measure. It must not be negative.
//
// DefaultLineColor defines the color of the lines DrawLine draws.
type MetaData struct {
	FontName         string
	FontGapY         float64
	FontSize         float64
	MarginLeft       float64
	MarginTop        float64
	MarginRight      float64
	MarginBottom     float64
	Unit             string
	PageSize         string
	Orientation      string
	DefaultLineWidth float64
	DefaultLineColor Color
}

// Generator lists all public methods of PDFGenerator.
type Generator interface {
	PrintPdfText(text string, styleStr string, alignStr string, maxWidth ...float64)
	PrintLnPdfText(text string, styleStr string, alignStr string, maxWidth ...float64)
	CountTextLines(text string, styleStr string, width float64) int
	DrawLine(x1 float64, y1 float64, x2 float64, y2 float64)
	PrintPdfTextFormatted(text string, styleStr string, alignStr string, borderStr string, fill bool, backgroundColor Color, cellHeight float64, cellWidth float64)
	NewLine(oldX float64)
	PreviousLine(oldX float64)

	RegisterMimeImageToPdf(cdnUrl *url.URL) (imageNameStr string)
	PlaceRegisteredImageOnPage(imageNameStr string, alignStr string, scale float64)
	GetRegisteredImageExtent(imageNameStr string) (w float64, h float64)
	ImageIsRegistered(imageNameStr string) bool

	PrintTableHeader(cells []string, columnWidth []float64, columnAlignStrings []string)
	PrintTableBody(cells [][]string, columnWidths []float64, columnAlignStrings []string, header ...string)
	PrintTableFooter(cells [][]string, columnWidths []float64, columnAlignStrings []string)

	GetPdf() *fpdf.Fpdf
	GetError() error
	SetError(err error)
	ComputeStringLength(str string) (length float64)

	GetFontName() string
	GetMarginLeft() float64
	GetMarginTop() float64
	GetMarginRight() float64
	GetMarginBottom() float64
	GetPrintableWidth() float64

	GetFontGapY() float64
	SetFontGapY(fontGapY float64)
	GetLineStep() float64
	GetFontSize() float64
	SetFontSize(textSize float64)
	GetCursor() (x float64, y float64)
	SetCursor(x float64, y float64)
	SetUnsafeCursor(x float64, y float64)

	NewPage()
	GetCurrentPageNumber() int
	GetTotalNumber() int
	GoToPage(pageNumber int)
}

// PDFGenerator must implement every method Generator lists.
var _ Generator = (*PDFGenerator)(nil)

// Color represents a specific color in red, green and blue values, each from 0 to 255
type Color struct {
	R uint8
	G uint8
	B uint8
}
