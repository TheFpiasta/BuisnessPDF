package generator

import (
	"SimpleInvoice/config"
	"fmt"
	"math"
	"net/http"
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
		pdf:                  pdf,
		data:                 data,
		strictErrorHandling:  strictErrorHandling,
		logger:               logger,
		registeredImageTypes: map[string]string{},
	}, nil
}

// skipOnError reports whether a method has to return without doing anything: strict error handling is on and an error is set.
func (core *PDFGenerator) skipOnError() bool {
	return core.strictErrorHandling && core.pdf.Err()
}

// PrintPdfText prints from the current cursor position a simple text cell in the PDF.
//
// text passed the string to print.
//
// styleStr defines the font style:
//
//	"" non-specific font style
//	"l" light font
//	"i" italic font
//	"b" bold font
//	"m" medium font
//
// alignStr set the align mode:
//
//	"L" align the left side of the text to the current cursor position
//	"R" align the right side of the text to the current cursor position
//	"C" align the center of the text to the current cursor position
func (core *PDFGenerator) PrintPdfText(text string, styleStr string, alignStr string) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	valideAlignStrs := map[string]bool{"L": true, "R": true, "C": true}
	if !valideAlignStrs[alignStr] {
		core.pdf.SetError(fmt.Errorf("PrintPdfText: alignStr must be \"L\", \"R\" or \"C\", got %q (text %q)", alignStr, text))
		return
	}

	if len(text) == 0 {
		core.logger.Warn().Msg("No text to print, return now. Please use NewLine() to print a new line.")
		return
	}

	if !core.checkStyle("PrintPdfText", styleStr, text) {
		return
	}
	// <--

	core.pdf.SetFont(core.data.FontName, styleStr, core.GetFontSize())
	_, lineHeight := core.pdf.GetFontSize()
	stringWidth := core.pdf.GetStringWidth(text) + 2

	switch alignStr {
	case "L":
		core.pdf.Cell(stringWidth, lineHeight, text)
	case "R":
		x := core.pdf.GetX()
		core.pdf.SetX(x - stringWidth)
		core.pdf.Cell(stringWidth, lineHeight, text)
	case "C":
		x := core.pdf.GetX()
		core.pdf.SetX(x - stringWidth/2)
		core.pdf.Cell(stringWidth, lineHeight, text)
	}
}

// checkStyle sets an error naming the calling function and returns false when styleStr is no style of the generator's font.
// OpenSans has the styles "", "l", "i", "b" and "m", the built-in fonts "", "b", "i" and "bi";
// each can be combined with "u" (underline) and "s" (strike-out), in lower or upper case.
func (core *PDFGenerator) checkStyle(function string, styleStr string, text string) bool {
	variant := strings.NewReplacer("u", "", "s", "").Replace(strings.ToLower(styleStr))
	validVariants, allowed := map[string]bool{"": true, "b": true, "i": true, "bi": true, "ib": true}, `"", "b", "i", "bi"`
	if core.data.FontName == FontOpenSans {
		validVariants, allowed = map[string]bool{"": true, "l": true, "i": true, "b": true, "m": true}, `"", "l", "i", "b", "m"`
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

// PrintLnPdfText prints from the current cursor position a simple text cell in the PDF
// and call NewLine() at the end.
//
// text passed the string to print.
// Use \n escape character to trigger NewLine() inside the text.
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
func (core *PDFGenerator) PrintLnPdfText(text string, styleStr string, alignStr string) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	valideAlignStrs := map[string]bool{"L": true, "R": true, "C": true}
	if !valideAlignStrs[alignStr] {
		core.pdf.SetError(fmt.Errorf("PrintLnPdfText: alignStr must be \"L\", \"R\" or \"C\", got %q (text %q)", alignStr, text))
		return
	}

	if len(text) == 0 {
		core.logger.Warn().Msg("No text to print, return now. Please use NewLine() to print a new line.")
		return
	}

	if !core.checkStyle("PrintLnPdfText", styleStr, text) {
		return
	}
	// <--

	lines := extractLinesFromText(text)
	referenceX := core.pdf.GetX()

	for _, line := range lines {
		if line != "" {
			core.PrintPdfText(line, styleStr, alignStr)
		}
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

	_, lineHeight := core.pdf.GetFontSize()
	newY := core.pdf.GetY() + direction*lineHeight + direction*core.data.FontGapY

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
// text passed the string to print.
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

	if borderStr != "1" && strings.Trim(strings.ToUpper(borderStr), "LTRB") != "" {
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

// RegisterMimeImageToPdf downloade a JPEG, PNG or GIF image (from mostly a Content Delivery Network (CDN)) URL
// and puts it in the current page.
// The image will be registered in the PDF but not place on a page!
// Use PlaceRegisteredImageOnPage to place the image on a page.
//
// cdnUrl specifies a parsed (CDN) URL.
//
// return imageNameStr, the image identifier for placing the image on a pdf page.
func (core *PDFGenerator) RegisterMimeImageToPdf(cdnUrl *url.URL) (imageNameStr string) {
	if core.skipOnError() {
		return
	}

	var rsp *http.Response

	rsp, err := http.Get(cdnUrl.String())
	if err != nil {
		core.pdf.SetError(fmt.Errorf("RegisterMimeImageToPdf: download image: %w", err))
		return
	}

	imageNameStr = cdnUrl.String()

	contentType := rsp.Header["Content-Type"][0]
	// not the PDF library's ImageTypeFromMime: it sets its own error first, which would hide the error below naming the image
	imageType := map[string]string{"image/png": "png", "image/jpg": "jpg", "image/jpeg": "jpg", "image/gif": "gif"}[contentType]

	switch imageType {
	case "jpg":
	case "png":
	case "gif":
		break
	default:
		core.pdf.SetError(fmt.Errorf("RegisterMimeImageToPdf: image %s has unsupported Content-Type %q, supported are image/jpeg, image/png and image/gif", imageNameStr, contentType))
		return ""
	}

	core.pdf.RegisterImageReader(cdnUrl.String(), imageType, rsp.Body)
	core.registeredImageTypes[imageNameStr] = imageType

	return imageNameStr
}

// PlaceRegisteredImageOnPage place a registered image (see RegisterMimeImageToPdf) on the current pdf page.
// The top side of the image will be snap to the current cursor position.
//
// imageNameStr specifies the registered image identifier.
//
// scale specifies the scaling factor into which the image is drawn.
// The value must be grater then 0. Use scaling of 1 for no scaling.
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
	if scale == 0 {
		core.pdf.SetError(fmt.Errorf("PlaceRegisteredImageOnPage: scale must not be 0 (image %s)", imageNameStr))
		return
	}

	if t := core.registeredImageTypes[imageNameStr]; t == "" {
		core.pdf.SetError(fmt.Errorf("PlaceRegisteredImageOnPage: image %s is not registered", imageNameStr))
		return
	}
	// <--

	imageInfoType := core.pdf.GetImageInfo(imageNameStr)
	posX, posY := core.GetCursor()
	imgWd, imgHt := imageInfoType.Extent()
	imgWd, imgHt = imgWd*scale, imgHt*scale

	switch alignStr {
	case "L":
		break
	case "R":
		posX = posX - imgWd
	case "C":
		posX = posX - (imgWd / 2.)
	default:
		core.pdf.SetError(fmt.Errorf("PlaceRegisteredImageOnPage: alignStr must be \"L\", \"R\" or \"C\", got %q (image %s)", alignStr, imageNameStr))
		return
	}

	if core.pdf.Ok() {
		core.pdf.Image(imageNameStr, posX, posY, imgWd, imgHt, false, core.registeredImageTypes[imageNameStr], 0, "")
	}

	return
}

// PrintTableHeader print a generic and clean styled table header.
//
// cells contain the displayed column names of the table header.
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
	_, lineHeight := core.pdf.GetFontSize()
	newlineHeight := lineHeight + core.data.FontGapY*2

	for i, cell := range cells {
		core.PrintPdfTextFormatted(cell, "b", columnAlignStrings[i], "TB", true, Color{R: 239, G: 239, B: 239}, newlineHeight, columnWidth[i])
	}

	core.SetCursor(referenceX, core.pdf.GetY()+newlineHeight)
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
func (core *PDFGenerator) PrintTableBody(cells [][]string, columnWidths []float64, columnAlignStrings []string) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if len(columnWidths) != len(columnAlignStrings) {
		core.pdf.SetError(fmt.Errorf("PrintTableBody: columnWidths has %d entries, but columnAlignStrings has %d", len(columnWidths), len(columnAlignStrings)))
		return
	}

	for i, row := range cells {
		if len(row) != len(columnWidths) {
			core.pdf.SetError(fmt.Errorf("PrintTableBody: row %d has %d cells, but the table has %d columns", i, len(row), len(columnWidths)))
			return
		}
	}
	// <--

	referenceX := core.pdf.GetX()
	_, lineHeight := core.pdf.GetFontSize()
	newlineHeight := lineHeight + core.data.FontGapY*2

	for _, row := range cells {
		var extractedLines [][]string
		var maxLines = 0

		for _, cell := range row {
			extractedItem := extractLinesFromText(cell)
			maxLines = int(math.Max(float64(maxLines), float64(len(extractedItem))))
			extractedLines = append(extractedLines, extractedItem)
		}

		for i := 0; i < maxLines; i++ {
			core.printTableBodyRow(extractedLines, i, maxLines, columnAlignStrings, newlineHeight, columnWidths, referenceX)
		}
	}
}

// printTableBodyRow prints one row of a table body.
//
// extractedLines includes all cells with the braked text.
//
// currentLine is used for detecting, if this row is the last row in the body.
//
// maxItems is used deine the death of the row.
// If one column includes less the maxItems content strings,
// the rest will be filled with empty content items to print the bottom boarder correctly.
//
// alignStrings specifies the align type of each column. Use:
//
//	"L" for align the left side of the text to the left side of the table cell,
//	"R" for align the right side of the text to the right side of the table cell, and
//	"C" for align the text to the center of the table cell.
//
// E.g. in an invoice table, typically use "L" for all strings and "R" for salary.
//
// newlineHeight specifies the overall row Height, for the amount of the maximum items in one column.
//
// columnWidth defines the width of each column. NOTE: use here the same widths as in PrintTableBody().
//
// referenceX defines the left row position to set the cursor at the end to a new line.
func (core *PDFGenerator) printTableBodyRow(extractedLines [][]string, currentLine int, maxItems int, alignStrings []string, newlineHeight float64, columnWidth []float64, referenceX float64) {
	for j, cell := range extractedLines {
		var text = ""
		var borderStr = ""

		if currentLine < len(cell) {
			text = cell[currentLine]
		}

		if currentLine == maxItems-1 {
			borderStr = "B"
		}

		core.PrintPdfTextFormatted(text, "", alignStrings[j], borderStr, false, Color{R: 239, G: 239, B: 239}, newlineHeight, columnWidth[j])
	}
	core.SetCursor(referenceX, core.pdf.GetY()+newlineHeight)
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
func (core *PDFGenerator) PrintTableFooter(cells [][]string, columnWidths []float64, columnAlignStrings []string) {
	if core.skipOnError() {
		return
	}

	// --> validate inputs
	if len(columnWidths) != len(columnAlignStrings) {
		core.pdf.SetError(fmt.Errorf("PrintTableFooter: columnWidths has %d entries, but columnAlignStrings has %d", len(columnWidths), len(columnAlignStrings)))
		return
	}

	for i, row := range cells {
		if len(row) != len(columnWidths) {
			core.pdf.SetError(fmt.Errorf("PrintTableFooter: row %d has %d cells, but the table has %d columns", i, len(row), len(columnWidths)))
			return
		}
	}
	// <--

	referenceX := core.pdf.GetX()
	_, lineHeight := core.pdf.GetFontSize()
	newlineHeight := lineHeight + core.data.FontGapY*2

	for i, row := range cells {
		boarderStr := ""
		fill := false
		styleStr := ""

		if len(cells)-1 == i {
			boarderStr = "BT"
			fill = true
			styleStr = "B"
		}

		for j, cell := range row {
			if cell == "" {
				core.PrintPdfTextFormatted(row[j], "", columnAlignStrings[j], "", false, Color{R: 239, G: 239, B: 239}, newlineHeight, columnWidths[j])
			} else {
				core.PrintPdfTextFormatted(row[j], styleStr, columnAlignStrings[j], boarderStr, fill, Color{R: 239, G: 239, B: 239}, newlineHeight, columnWidths[j])
			}
		}

		core.SetCursor(referenceX, core.pdf.GetY()+newlineHeight)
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
