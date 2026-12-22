package generator

import (
	"SimpleInvoice/config"
	"bytes"
	"fmt"
	"math"
	"net/url"
	"strings"

	"codeberg.org/go-pdf/fpdf"
	"github.com/rs/zerolog"
)

// validUnits are the units of length MetaData.Unit accepts.
var validUnits = map[string]bool{"pt": true, "mm": true, "cm": true, "in": true}

// NewPDFGenerator creates a PDFGenerator from data. headerFunction and footerFunction print the header and footer of every page.
//
// strictErrorHandling decides what the methods do once an error is set:
// true makes every method return without doing anything, false lets every method still run.
// Either way the first error is kept; GetError returns it.
func NewPDFGenerator(data MetaData, strictErrorHandling bool, logger *zerolog.Logger, headerFunction func(), footerFunction func(isLastPage bool)) (gen *PDFGenerator, err error) {
	// --> validate inputs
	if data.FontSize <= 0 {
		return nil, fmt.Errorf("NewPDFGenerator: FontSize must be greater than 0, got %g", data.FontSize)
	}

	if !validUnits[data.Unit] {
		return nil, fmt.Errorf("NewPDFGenerator: Unit must be pt, mm, cm or in, got %q", data.Unit)
	}

	nonNegativeFields := []struct {
		name  string
		value float64
	}{
		{name: "FontGapY", value: data.FontGapY},
		{name: "MarginLeft", value: data.MarginLeft},
		{name: "MarginTop", value: data.MarginTop},
		{name: "MarginRight", value: data.MarginRight},
		{name: "MarginBottom", value: data.MarginBottom},
		{name: "DefaultLineWidth", value: data.DefaultLineWidth},
	}
	for _, field := range nonNegativeFields {
		if field.value < 0 {
			return nil, fmt.Errorf("NewPDFGenerator: %s must not be negative, got %g", field.name, field.value)
		}
	}
	// <--

	pdf := fpdf.New(data.Orientation, data.Unit, data.PageSize, "")
	if pdf.Err() {
		return nil, fmt.Errorf("NewPDFGenerator: create PDF with page size %q and orientation %q: %w", data.PageSize, data.Orientation, pdf.Error())
	}

	if data.FontName == FontOpenSans {
		if err := registerOpenSans(pdf, config.Pdf.FontDirectory); err != nil {
			return nil, fmt.Errorf("NewPDFGenerator: set up PDF with font %q: %w", data.FontName, err)
		}
	}
	pdf.SetFont(data.FontName, "", data.FontSize)
	pdf.SetMargins(data.MarginLeft, data.MarginTop, data.MarginRight)
	pdf.SetLineWidth(data.DefaultLineWidth)
	pdf.SetDrawColor(int(data.DefaultLineColor.R), int(data.DefaultLineColor.G), int(data.DefaultLineColor.B))
	pdf.SetAutoPageBreak(true, data.MarginBottom)
	pdf.SetHeaderFuncMode(headerFunction, true)
	pdf.SetFooterFuncLpi(footerFunction)
	pdf.SetHomeXY()

	if pdf.Err() {
		return nil, fmt.Errorf("NewPDFGenerator: set up PDF with font %q: %w", data.FontName, pdf.Error())
	}

	return &PDFGenerator{
		pdf:                 pdf,
		data:                data,
		strictErrorHandling: strictErrorHandling,
		logger:              logger,
	}, nil
}

// skipOnError reports whether a method has to return without doing anything: strict error handling is on and an error is set.
func (core *PDFGenerator) skipOnError() bool {
	return core.strictErrorHandling && core.pdf.Err()
}

// PrintPdfText prints text from the current cursor position. The cursor ends one cell margin behind the last line.
//
// text passed the string to print. Each line ("\n" or "\r\n" ends a line, leading spaces are removed) is wrapped
// into lines no wider than the room the printable area leaves for alignStr at the cursor, or than maxWidth if given;
// a word wider than that is split. The lines are printed one below the other, one NewLine apart.
//
// styleStr defines the font style:
//
//	"" non-specific font style
//	"l" light font
//	"i" italic font
//	"b" bold font
//	"m" medium font
//
// alignStr set the align mode; the text edge it names lies exactly on the cursor's x:
//
//	"L" align the left side of the text to the current cursor position, the room reaches to the right margin
//	"R" align the right side of the text to the current cursor position, the room reaches to the left margin
//	"C" align the center of the text to the current cursor position, the room is twice the way to the nearer margin
//
// maxWidth optionally takes one width, greater than 0, in the unit of measure specified in NewPDFGenerator();
// it replaces the room to the margins, also where it reaches beyond them. No room, or a line that would reach
// outside the page, is an error.
func (core *PDFGenerator) PrintPdfText(text string, styleStr string, alignStr string, maxWidth ...float64) {
	if core.skipOnError() || !core.checkTextInput("PrintPdfText", text, styleStr, alignStr, maxWidth) {
		return
	}

	core.printLines("PrintPdfText", text, styleStr, alignStr, maxWidth)
}

// horizontalAlignShares holds the alignments of PrintPdfText, PrintLnPdfText and PlaceRegisteredImageOnPage,
// each with the share of the text or image width that lies left of the cursor's x.
var horizontalAlignShares = map[string]float64{"L": 0, "C": 0.5, "R": 1}

// checkAlign sets an error naming the function and the aligned subject (kind and name, e.g. text "Summe")
// and returns false when alignStr is not "L", "R" or "C".
func (core *PDFGenerator) checkAlign(function string, alignStr string, kind string, name string) bool {
	if _, ok := horizontalAlignShares[alignStr]; ok {
		return true
	}

	core.pdf.SetError(fmt.Errorf("%s: alignStr must be \"L\", \"R\" or \"C\", got %q (%s %q)", function, alignStr, kind, name))
	return false
}

// checkTextInput validates the inputs of PrintPdfText and PrintLnPdfText, named by function, and reports whether text is to be printed:
// an invalid alignment, maxWidth or style sets an error, an empty text is only logged.
func (core *PDFGenerator) checkTextInput(function string, text string, styleStr string, alignStr string, maxWidth []float64) bool {
	if !core.checkAlign(function, alignStr, "text", text) {
		return false
	}

	if len(maxWidth) > 1 {
		core.pdf.SetError(fmt.Errorf("%s: maxWidth takes one value, got %d (text %q)", function, len(maxWidth), text))
		return false
	}
	if len(maxWidth) == 1 && maxWidth[0] <= 0 {
		core.pdf.SetError(fmt.Errorf("%s: maxWidth must be greater than 0, got %g (text %q)", function, maxWidth[0], text))
		return false
	}

	if len(text) == 0 {
		core.logger.Warn().Msg("No text to print, return now. Please use NewLine() to print a new line.")
		return false
	}

	return core.checkStyle(function, styleStr, text)
}

// printLines prints text in styleStr from the cursor: its lines, wrapped into maxWidth or else into the room the printable area
// leaves for alignStr, one below the other with the alignStr edge at the cursor's x. The cursor ends one cell margin behind the last line.
// When there is no room or a line would reach outside the page, it sets an error naming function, prints nothing and returns false.
func (core *PDFGenerator) printLines(function string, text string, styleStr string, alignStr string, maxWidth []float64) bool {
	core.pdf.SetFont(core.data.FontName, styleStr, core.GetFontSize())
	anchorX := core.pdf.GetX()

	var width float64
	if len(maxWidth) == 1 {
		width = maxWidth[0]
	} else {
		width = core.roomAt(anchorX, alignStr)
	}

	if width <= 0 {
		left, right, _, _ := core.printableArea()
		core.pdf.SetError(fmt.Errorf("%s: no room for the text at x %.2f with alignStr %q, the printable area is [%.2f, %.2f] (text %q)", function, anchorX, alignStr, left, right, text))
		return false
	}

	lines := core.wrapText(text, width)
	share := horizontalAlignShares[alignStr]

	// all lines are checked before the first is printed, so an error leaves nothing half printed;
	// only a maxWidth wider than the room can move a line off the page
	pageWidth, _ := core.pdf.GetPageSize()
	for _, line := range lines {
		lineWidth := core.pdf.GetStringWidth(line)
		// a negative x would be read by the PDF library as a distance from the right page edge
		if textX := anchorX - share*lineWidth; textX < 0 || textX+lineWidth > pageWidth {
			core.pdf.SetError(fmt.Errorf("%s: the line %q would span x [%.2f, %.2f], outside the page [0.00, %.2f] (text %q)", function, line, textX, textX+lineWidth, pageWidth, text))
			return false
		}
	}

	_, lineHeight := core.pdf.GetFontSize()
	cellMargin := core.pdf.GetCellMargin()

	for i, line := range lines {
		if i > 0 {
			core.NewLine(anchorX)
		}
		if line == "" {
			continue
		}

		lineWidth := core.pdf.GetStringWidth(line)
		core.pdf.SetX(anchorX - share*lineWidth)
		// a right-aligned cell one cell margin wider than the line puts the text's left edge exactly on x and keeps the cell margin
		// behind the text as gap to following text; a cell padded on both sides would start left of x, left of the page for x 0
		core.pdf.CellFormat(lineWidth+cellMargin, lineHeight, line, "", 0, "R", false, 0, "")
	}

	return true
}

// CountTextLines returns the number of lines PrintPdfText and PrintLnPdfText print for text in styleStr at the current font size
// when wrapped into width (in the unit of measure specified in NewPDFGenerator()), 0 for an empty text.
// It prints nothing, and the cursor and the current style stay. A width not greater than 0 or an unknown style sets an error and returns 0.
func (core *PDFGenerator) CountTextLines(text string, styleStr string, width float64) int {
	if core.skipOnError() || text == "" {
		return 0
	}

	// --> validate inputs
	if width <= 0 {
		core.pdf.SetError(fmt.Errorf("CountTextLines: width must be greater than 0, got %g (text %q)", width, text))
		return 0
	}

	if !core.checkStyle("CountTextLines", styleStr, text) {
		return 0
	}
	// <--

	currentStyle := core.pdf.GetFontStyle()
	core.pdf.SetFont(core.data.FontName, styleStr, core.GetFontSize())
	lineCount := len(core.wrapText(text, width))
	core.pdf.SetFont(core.data.FontName, currentStyle, core.GetFontSize())

	return lineCount
}

// roomAt returns the width text aligned at x by alignStr has inside the printable area: the way to the right margin for "L",
// to the left margin for "R" and twice the way to the nearer margin for "C".
func (core *PDFGenerator) roomAt(x float64, alignStr string) float64 {
	left, right, _, _ := core.printableArea()

	switch alignStr {
	case "L":
		return right - x
	case "R":
		return x - left
	default:
		return 2 * min(x-left, right-x)
	}
}

// wrapText splits text into its lines (see extractLinesFromText) and wraps each into lines no wider than width,
// measured in the current font; a word wider than width is split. An empty line stays one empty line.
func (core *PDFGenerator) wrapText(text string, width float64) []string {
	// the PDF library's split keeps a cell margin free on both sides of the text
	splitWidth := width + 2*core.pdf.GetCellMargin()

	var lines []string
	for _, line := range extractLinesFromText(text) {
		if line == "" {
			lines = append(lines, "")
			continue
		}
		lines = append(lines, core.pdf.SplitText(line, splitWidth)...)
	}

	return lines
}

// styleModifiers removes the modifiers u (underline) and s (strike-out) from a lower-case style.
var styleModifiers = strings.NewReplacer("u", "", "s", "")

// builtInFontVariants and openSansVariants are the styles of the built-in fonts and of OpenSans without modifiers, in lower case.
var (
	builtInFontVariants = map[string]bool{"": true, "b": true, "i": true, "bi": true, "ib": true}
	openSansVariants    = map[string]bool{"": true, "l": true, "i": true, "b": true, "m": true}
)

// checkStyle sets an error naming the calling function and returns false when styleStr is no style of the generator's font.
// OpenSans has the styles "", "l", "i", "b" and "m", the built-in fonts "", "b", "i" and "bi";
// each can be combined with "u" (underline) and "s" (strike-out), in lower or upper case.
func (core *PDFGenerator) checkStyle(function string, styleStr string, text string) bool {
	variant := styleModifiers.Replace(strings.ToLower(styleStr))
	validVariants, allowed := builtInFontVariants, `"", "b", "i", "bi"`
	if core.data.FontName == FontOpenSans {
		validVariants, allowed = openSansVariants, `"", "l", "i", "b", "m"`
	}

	if validVariants[variant] {
		return true
	}

	core.pdf.SetError(fmt.Errorf("%s: styleStr %q is no style of font %q, allowed are %s, each optionally with u (underline) and s (strike-out) (text %q)", function, styleStr, core.data.FontName, allowed, text))
	return false
}

// isCellAlign reports whether alignStr is an alignment the PDF library's CellFormat understands:
// "J" (justified), or at most one of L, C, R (horizontal) combined with at most one of T, M, B, A (vertical).
func isCellAlign(alignStr string) bool {
	if alignStr == "J" {
		return true
	}

	horizontal, vertical := 0, 0
	for _, letter := range alignStr {
		switch {
		case strings.ContainsRune("LCR", letter):
			horizontal++
		case strings.ContainsRune("TMBA", letter):
			vertical++
		default:
			return false
		}
	}

	return horizontal <= 1 && vertical <= 1
}

// PrintLnPdfText prints text from the current cursor position like PrintPdfText
// and calls NewLine() at the end, at the cursor's x before the print.
//
// text passed the string to print.
// Use \n escape character to trigger NewLine() inside the text; long lines are wrapped as in PrintPdfText.
//
// styleStr defines the font style:
//
//	"" non-specific font style,
//	"l" light font,
//	"i" italic font,
//	"b" bold font, or
//	"m" medium font.
//
// alignStr set the align mode:
//
//	"L" align the left side of the text to the current cursor position,
//	"R" align the right side of the text to the current cursor position, or
//	"C" align the center of the text to the current cursor position.
//
// maxWidth optionally replaces the room to the margins, as in PrintPdfText.
func (core *PDFGenerator) PrintLnPdfText(text string, styleStr string, alignStr string, maxWidth ...float64) {
	if core.skipOnError() || !core.checkTextInput("PrintLnPdfText", text, styleStr, alignStr, maxWidth) {
		return
	}

	referenceX := core.pdf.GetX()
	if core.printLines("PrintLnPdfText", text, styleStr, alignStr, maxWidth) {
		core.NewLine(referenceX)
	}
}

// NewLine sets the cursor on the next line, one line of the current font size plus the line gap further down, at x oldX
// (mostly the start x of the current line).
// A line below the bottom margin is no error: the next print breaks the page.
func (core *PDFGenerator) NewLine(oldX float64) {
	core.moveLine("NewLine", oldX, 1)
}

// PreviousLine sets the cursor on the previous line, one line of the current font size plus the line gap further up, at x oldX
// (mostly the start x of the current line).
// A line above the top margin is an error and leaves the cursor where it is.
func (core *PDFGenerator) PreviousLine(oldX float64) {
	core.moveLine("PreviousLine", oldX, -1)
}

// moveLine moves the cursor one line down (direction 1) or up (direction -1) and sets x to oldX.
// function names the calling method in errors.
func (core *PDFGenerator) moveLine(function string, oldX float64, direction float64) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if oldX < 0 {
		core.pdf.SetError(fmt.Errorf("%s: oldX must not be negative, got %g", function, oldX))
		return
	}
	// <--

	newY := core.pdf.GetY() + direction*core.GetLineStep()

	if direction < 0 && newY < core.data.MarginTop {
		core.pdf.SetError(fmt.Errorf("%s: the line would start at y %.2f, above the top margin %.2f", function, newY, core.data.MarginTop))
		return
	}

	core.pdf.SetXY(oldX, newY)
}

// extractLinesFromText splits text into its lines at "\n" and "\r\n" and removes the leading spaces of each line.
func extractLinesFromText(text string) []string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimLeft(line, " ")
	}

	return lines
}

// PrintPdfTextFormatted prints from the current cursor position a formatted text cell in the PDF
// (e.g. with boarders or background color).
//
// text passed the string to print, as one line: it is not wrapped and not split at "\n" (the table functions do that before).
//
// styleStr defines the font style:
//
//	 "" non-specific font style
//		"l" light font
//		"i" italic font
//		"b" bold font
//		"m" medium font
//
// *alignStr* set the align mode. The default alignment is left middle.
//
//	Horizontal alignment is controlled by including "L", "C" or "R" (left, center, right) in alignStr.
//	Vertical alignment is controlled by including "T", "M", "B" or "A" (top, middle, bottom, baseline) in alignStr.
//
// borderStr specifies how the cell border will be drawn:
//
//	An empty string indicates no border,
//	"1" indicates a full border,
//	one or more of "L", "T", "R" and "B" indicate the left, top, right and bottom sides of the border.
//
// fill defines, whether the background is set to the background color or not. If false, use a transparent background.
//
// backgroundColor defines the background color using the Color.
//
// cellHeight specifies the total height of the cell in the unit of measure specified in NewPDFGenerator().
//
// cellWidth specifies the total width of the cell in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) PrintPdfTextFormatted(text string, styleStr string, alignStr string, borderStr string, fill bool, backgroundColor Color, cellHeight float64, cellWidth float64) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if !isCellAlign(alignStr) {
		core.pdf.SetError(fmt.Errorf("PrintPdfTextFormatted: alignStr must be \"J\" or combine at most one of L, C, R with at most one of T, M, B, A, got %q (text %q)", alignStr, text))
		return
	}

	if cellHeight <= 0 {
		core.pdf.SetError(fmt.Errorf("PrintPdfTextFormatted: cellHeight must be greater than 0, got %g (text %q)", cellHeight, text))
		return
	}
	if cellWidth <= 0 {
		core.pdf.SetError(fmt.Errorf("PrintPdfTextFormatted: cellWidth must be greater than 0, got %g (text %q)", cellWidth, text))
		return
	}

	if !core.checkStyle("PrintPdfTextFormatted", styleStr, text) {
		return
	}

	if !isCellBorder(borderStr) {
		core.pdf.SetError(fmt.Errorf("PrintPdfTextFormatted: borderStr must be empty, \"1\" or a combination of L, T, R and B, got %q (text %q)", borderStr, text))
		return
	}
	// <--

	core.pdf.SetFont(core.data.FontName, styleStr, core.GetFontSize())
	if fill {
		core.pdf.SetFillColor(int(backgroundColor.R), int(backgroundColor.G), int(backgroundColor.B))
	}
	core.pdf.CellFormat(cellWidth, cellHeight, text, borderStr, 0, alignStr, fill, 0, "")
}

// isCellBorder reports whether borderStr is a border the PDF library's CellFormat understands:
// empty, "1" (full border) or any of L, T, R and B (the sides), in lower or upper case.
func isCellBorder(borderStr string) bool {
	if borderStr == "1" {
		return true
	}

	for _, letter := range borderStr {
		if !strings.ContainsRune("LTRBltrb", letter) {
			return false
		}
	}

	return true
}

// DrawLine draws a line between two points, in the MetaData's DefaultLineWidth and DefaultLineColor.
// The cursor does not move.
//
// x1 and y1 define the abscissa (x) and ordinate (y) of the start point.
//
// x2 and y2 define the abscissa (x) and ordinate (y) of the end point.
//
// Both points must lie on the page.
func (core *PDFGenerator) DrawLine(x1 float64, y1 float64, x2 float64, y2 float64) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	pageWidth, pageHeight := core.pdf.GetPageSize()
	if !core.checkInPage("DrawLine", "x1", x1, pageWidth) || !core.checkInPage("DrawLine", "x2", x2, pageWidth) ||
		!core.checkInPage("DrawLine", "y1", y1, pageHeight) || !core.checkInPage("DrawLine", "y2", y2, pageHeight) {
		return
	}
	// <--

	core.pdf.Line(x1, y1, x2, y2)
}

// checkInPage sets an error naming the function, the coordinate and its value and returns false
// when value lies outside [0, limit], limit being the page width or height.
func (core *PDFGenerator) checkInPage(function string, coordinate string, value float64, limit float64) bool {
	if value < 0 || value > limit {
		core.pdf.SetError(fmt.Errorf("%s: %s %.2f is outside the page [0.00, %.2f]", function, coordinate, value, limit))
		return false
	}

	return true
}

// RegisterMimeImageToPdf downloads a JPEG or PNG image (from mostly a Content Delivery Network (CDN)) URL
// and registers it in the PDF, but does not place it on a page. Use PlaceRegisteredImageOnPage to place the image on a page.
// The URL and every URL the download is redirected to have to match one of config.Logo.AllowedURLPatterns;
// the download takes at most config.Logo.DownloadTimeout and config.Logo.MaxBytes bytes.
//
// cdnUrl specifies a parsed (CDN) URL.
//
// return imageNameStr, the image identifier for placing the image on a pdf page, or "" when the image is not registered.
// An image that cannot be downloaded or read sets an *ImageError. Once an error is set, the PDF library registers no image,
// so nothing is downloaded.
func (core *PDFGenerator) RegisterMimeImageToPdf(cdnUrl *url.URL) (imageNameStr string) {
	if core.pdf.Err() {
		return ""
	}

	imageNameStr = cdnUrl.String()
	imageType, data, err := downloadImage(imageNameStr)
	if err != nil {
		core.pdf.SetError(fmt.Errorf("RegisterMimeImageToPdf: %w", err))
		return ""
	}

	core.pdf.RegisterImageReader(imageNameStr, imageType, bytes.NewReader(data))
	if readError := core.pdf.Error(); readError != nil {
		// the PDF library sets its own error for data it cannot read; it is replaced by the ImageError naming the image
		core.pdf.ClearError()
		core.pdf.SetError(fmt.Errorf("RegisterMimeImageToPdf: %w", &ImageError{URL: imageNameStr, Reason: ImageNotSupported, Err: readError}))
		return ""
	}

	return imageNameStr
}

// PlaceRegisteredImageOnPage place a registered image (see RegisterMimeImageToPdf) on the current pdf page.
// The top side of the image will be snap to the current cursor position.
//
// imageNameStr specifies the registered image identifier.
//
// scale specifies the scaling factor into which the image is drawn.
// The value must be a finite number greater than 0. Use scaling of 1 for no scaling.
// E.g. a value of 0.5 means draw the image in half the size of the original
// and a value of 3 means draw the image in the triple size of the original.
//
// alignStr specifies the horizontal align type. Use:
//
//	"L" for align the left side of the image to the cursor,
//	"R" for align the right side of the image to the cursor, and
//	"C" for align the center of the image to the cursor.
func (core *PDFGenerator) PlaceRegisteredImageOnPage(imageNameStr string, alignStr string, scale float64) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if !(scale > 0) || math.IsInf(scale, 1) {
		core.pdf.SetError(fmt.Errorf("PlaceRegisteredImageOnPage: scale must be a finite number greater than 0, got %g (image %s)", scale, imageNameStr))
		return
	}

	if !core.ImageIsRegistered(imageNameStr) {
		core.pdf.SetError(fmt.Errorf("PlaceRegisteredImageOnPage: image %s is not registered", imageNameStr))
		return
	}

	if !core.checkAlign("PlaceRegisteredImageOnPage", alignStr, "image", imageNameStr) {
		return
	}
	// <--

	posX, posY := core.GetCursor()
	imgWd, imgHt := core.pdf.GetImageInfo(imageNameStr).Extent()
	imgWd, imgHt = imgWd*scale, imgHt*scale
	posX -= imgWd * horizontalAlignShares[alignStr]

	if core.pdf.Ok() {
		// the image is registered, so the library takes its type from the registration
		core.pdf.Image(imageNameStr, posX, posY, imgWd, imgHt, false, "", 0, "")
	}
}

// PrintTableHeader print a generic and clean styled table header.
//
// cells contain the displayed column names of the table header. A cell breaks at "\n" and wraps into its column,
// and the header row is as tall as its cell with the most lines.
//
// columnWidth defines the width of each column. NOTE: in general use here the same widths as in PrintTableBody()
func (core *PDFGenerator) PrintTableHeader(cells []string, columnWidth []float64, columnAlignStrings []string) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if len(cells) != len(columnWidth) {
		core.pdf.SetError(fmt.Errorf("PrintTableHeader: cells has %d entries, but columnWidth has %d", len(cells), len(columnWidth)))
		return
	}

	if len(columnAlignStrings) != len(columnWidth) {
		core.pdf.SetError(fmt.Errorf("PrintTableHeader: columnAlignStrings has %d entries, but columnWidth has %d", len(columnAlignStrings), len(columnWidth)))
		return
	}
	// <--

	referenceX := core.pdf.GetX()
	core.printTableRow(core.wrapTableRow(cells, columnWidth, tableHeaderFormat), columnWidth, columnAlignStrings, referenceX)
}

// tableFillColor is the background of the table header and of the last footer row.
var tableFillColor = Color{R: 239, G: 239, B: 239}

// tableRowFormat is the look of a table row: the font style, whether the background is filled with tableFillColor,
// whether the row has a border line at its top and at its bottom, and whether empty cells are printed plain, without fill and borders.
type tableRowFormat struct {
	styleStr        string
	fill            bool
	topBorder       bool
	bottomBorder    bool
	plainEmptyCells bool
}

var (
	tableHeaderFormat = tableRowFormat{styleStr: "b", fill: true, topBorder: true, bottomBorder: true}
	tableBodyFormat   = tableRowFormat{bottomBorder: true}
	// tableFooterFormat is every footer row but the last, printed plain
	tableFooterFormat = tableRowFormat{}
	// tableTotalFormat is the last footer row, styled like the header
	tableTotalFormat = tableRowFormat{styleStr: "b", fill: true, topBorder: true, bottomBorder: true, plainEmptyCells: true}
)

// wrappedTableRow is a table row ready to print: its cells, the lines of each cell, its line count (the most lines of a cell)
// and the format it is wrapped in and printed with.
type wrappedTableRow struct {
	cells     []string
	lines     [][]string
	lineCount int
	format    tableRowFormat
}

// wrapTableRow wraps each cell of row into its column of columnWidths, measured in the style of format;
// the text keeps one cell margin to each side of its column.
func (core *PDFGenerator) wrapTableRow(row []string, columnWidths []float64, format tableRowFormat) wrappedTableRow {
	core.pdf.SetFont(core.data.FontName, format.styleStr, core.GetFontSize())
	cellMargin := core.pdf.GetCellMargin()

	wrapped := wrappedTableRow{cells: row, lines: make([][]string, len(row)), lineCount: 1, format: format}
	for i, cell := range row {
		wrapped.lines[i] = core.wrapText(cell, columnWidths[i]-2*cellMargin)
		wrapped.lineCount = max(wrapped.lineCount, len(wrapped.lines[i]))
	}

	return wrapped
}

// tableLineHeight is the height of one text line of a table row: one line of the current font size plus the line gap above and below.
func (core *PDFGenerator) tableLineHeight() float64 {
	_, lineHeight := core.pdf.GetFontSize()
	return lineHeight + 2*core.data.FontGapY
}

// printTableRow prints row line by line from the cursor, with the top border on its first line and the bottom border on its last,
// and sets the cursor to referenceX below the row. A cell with fewer lines than the row is printed empty on the remaining lines.
func (core *PDFGenerator) printTableRow(row wrappedTableRow, columnWidths []float64, columnAlignStrings []string, referenceX float64) {
	lineHeight := core.tableLineHeight()

	for line := range row.lineCount {
		borderStr := ""
		if line == 0 && row.format.topBorder {
			borderStr += "T"
		}
		if line == row.lineCount-1 && row.format.bottomBorder {
			borderStr += "B"
		}

		for i, cellLines := range row.lines {
			text := ""
			if line < len(cellLines) {
				text = cellLines[line]
			}

			styleStr, cellBorderStr, fill := row.format.styleStr, borderStr, row.format.fill
			if row.format.plainEmptyCells && row.cells[i] == "" {
				styleStr, cellBorderStr, fill = "", "", false
			}
			core.PrintPdfTextFormatted(text, styleStr, columnAlignStrings[i], cellBorderStr, fill, tableFillColor, lineHeight, columnWidths[i])
		}

		core.SetCursor(referenceX, core.pdf.GetY()+lineHeight)
	}
}

// checkTableRows sets an error naming the function and returns false when columnWidths and columnAlignStrings differ in length
// or a row of cells has another number of cells than the table has columns.
func (core *PDFGenerator) checkTableRows(function string, cells [][]string, columnWidths []float64, columnAlignStrings []string) bool {
	if len(columnWidths) != len(columnAlignStrings) {
		core.pdf.SetError(fmt.Errorf("%s: columnWidths has %d entries, but columnAlignStrings has %d", function, len(columnWidths), len(columnAlignStrings)))
		return false
	}

	for i, row := range cells {
		if len(row) != len(columnWidths) {
			core.pdf.SetError(fmt.Errorf("%s: row %d has %d cells, but the table has %d columns", function, i, len(row), len(columnWidths)))
			return false
		}
	}

	return true
}

// PrintTableBody prints a generic and clean styled table content rows.
//
// cells contains an array with includes all rows.
// Each row is an array by its self includes the information of each cell.
// In fact, cells can be described as [rowNumber][columnNumber]contentString.
//
// columnWidths defines the width of each column. NOTE: in general use here the same widths as in PrintTableHeader().
//
// columnAlignStrings specifies the align type of each column. Use:
//
//	"L" for align the left side of the text to the left side of the table cell,
//	"R" for align the right side of the text to the right side of the table cell, and
//	"C" for align the text to the center of the table cell.
//
// E.g. in an invoice table, typically use "L" for all strings and "R" for salary.
//
// A cell breaks at "\n" and wraps into its column; a row is as tall as its cell with the most lines.
//
// header optionally takes the table's header cells, one per column, printed like PrintTableHeader with columnWidths and columnAlignStrings.
// When the configuration's Pdf.RepeatTableHeader is on, the body prints it at the top of every page it continues on,
// and a row that does not fit the rest of the page moves whole to the next page.
func (core *PDFGenerator) PrintTableBody(cells [][]string, columnWidths []float64, columnAlignStrings []string, header ...string) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if !core.checkTableRows("PrintTableBody", cells, columnWidths, columnAlignStrings) {
		return
	}

	if len(header) > 0 && len(header) != len(columnWidths) {
		core.pdf.SetError(fmt.Errorf("PrintTableBody: header has %d cells, but the table has %d columns", len(header), len(columnWidths)))
		return
	}
	// <--

	referenceX := core.pdf.GetX()
	repeatHeader := config.Pdf.RepeatTableHeader && len(header) > 0

	for _, row := range cells {
		wrapped := core.wrapTableRow(row, columnWidths, tableBodyFormat)

		if repeatHeader && !core.fitsOnPage(float64(wrapped.lineCount)*core.tableLineHeight()) {
			core.NewPage()
			core.pdf.SetX(referenceX)
			core.printTableRow(core.wrapTableRow(header, columnWidths, tableHeaderFormat), columnWidths, columnAlignStrings, referenceX)
		}

		core.printTableRow(wrapped, columnWidths, columnAlignStrings, referenceX)
	}
}

// fitsOnPage reports whether a block of height fits between the cursor and the automatic page break;
// without automatic page breaks everything fits.
func (core *PDFGenerator) fitsOnPage(height float64) bool {
	autoPageBreak, breakMargin := core.pdf.GetAutoPageBreak()
	_, pageHeight := core.pdf.GetPageSize()

	return !autoPageBreak || core.pdf.GetY()+height <= pageHeight-breakMargin
}

// PrintTableFooter prints a generic and clean styled table footer.
// The last row of the footer will be print in the same style as the table header.
//
// cells contains an array with includes all rows.
// Each row is an array by its self includes the information of each cell.
// In fact, cells can be described as [rowNumber][columnNumber]contentString.
//
// columnWidths defines the width of each column.
//
// columnAlignStrings specifies the align type of each column. Use:
//
//	"L" for align the left side of the text to the left side of the table cell,
//	"R" for align the right side of the text to the right side of the table cell, and
//	"C" for align the text to the center of the table cell.
//
// E.g. in an invoice table, typically use "L" for all strings and "R" for salary.
//
// A cell breaks at "\n" and wraps into its column; a row is as tall as its cell with the most lines.
// Empty cells are printed without style, fill and borders.
func (core *PDFGenerator) PrintTableFooter(cells [][]string, columnWidths []float64, columnAlignStrings []string) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if !core.checkTableRows("PrintTableFooter", cells, columnWidths, columnAlignStrings) {
		return
	}
	// <--

	referenceX := core.pdf.GetX()

	for i, row := range cells {
		format := tableFooterFormat
		if i == len(cells)-1 {
			format = tableTotalFormat
		}

		core.printTableRow(core.wrapTableRow(row, columnWidths, format), columnWidths, columnAlignStrings, referenceX)
	}
}

// NewPage adds a page: it prints the footer of the current page, if there is one, and the header of the new page,
// and sets the cursor to the top left margin. Once an error is set, it does nothing.
func (core *PDFGenerator) NewPage() {
	core.pdf.AddPage()
}

// ComputeStringLength returns the length of str in the current font and font size, in the unit of measure specified in NewPDFGenerator().
func (core *PDFGenerator) ComputeStringLength(str string) (length float64) {
	return core.pdf.GetStringWidth(str)
}
