package din5008a

import (
	"SimpleInvoice/config"
	"SimpleInvoice/generator"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/rs/zerolog"
)

type InfoData struct {
	Name  string
	Value string
}

func FullAddressesAndInfoPart(pdfGen *generator.PDFGenerator, senderInfo FullAddress, receiverAddress FullAddress, data []InfoData) {
	SenderAddress(pdfGen, senderInfo)
	ReceiverAddress(pdfGen, receiverAddress)
	MetaInfo(pdfGen, data)
}

// RegisterLogo downloads and registers the logo at logoURL once, before the first page, and returns its image name for
// MimeImageHeader. A URL that cannot be parsed or a logo that cannot be registered sets an error and returns "".
func RegisterLogo(pdfGen *generator.PDFGenerator, logoURL string) (imageName string) {
	urlStruct, err := url.Parse(logoURL)
	if err != nil {
		pdfGen.SetError(fmt.Errorf("RegisterLogo: parse logo URL: %w", err))
		return ""
	}

	return pdfGen.RegisterMimeImageToPdf(urlStruct)
}

// MimeImageHeader places the logo registered as imageName (see RegisterLogo) right-aligned in the DIN 5008 letterhead:
// as large as fits the letterhead box (at most 22 mm high and 190 mm wide, 5 mm below the page top and 10 mm from both
// page edges), then scaled by logoScale. logoScale must be from 0 to 1; 0 means 1, the full size.
// Without a registered logo or with logoScale outside 0 to 1 it sets an error and places nothing.
func MimeImageHeader(pdfGen *generator.PDFGenerator, imageName string, logoScale float64) {
	const marginRight = Width - MetaInfoStopX
	const marginTop = 5.

	const startX = HeaderStopX - marginRight
	const startY = HeaderStartY + marginTop
	const maxImageHeight = HeaderStopY - marginTop
	const maxImageWidth = startX - (HeaderStartX + marginRight)

	if !(logoScale >= 0 && logoScale <= 1) {
		pdfGen.SetError(fmt.Errorf("MimeImageHeader: logoScale must be from 0 to 1, got %g (logo %s)", logoScale, imageName))
		return
	}
	if logoScale == 0 {
		logoScale = 1
	}

	imgWidth, imgHeight := pdfGen.GetRegisteredImageExtent(imageName)
	pdfGen.SetUnsafeCursor(startX, startY)
	scale := min(maxImageHeight/imgHeight, maxImageWidth/imgWidth) * logoScale
	pdfGen.PlaceRegisteredImageOnPage(imageName, "R", scale)
}

// MetaInfo prints data as the DIN 5008 info block, one row per entry: the name at the block's left edge, the value right of the
// widest name. An entry with an empty value is dropped with its name. A block too wide or too long for the DIN 5008 info block
// sets a FitError, and nothing is printed.
func MetaInfo(pdfGen *generator.PDFGenerator, data []InfoData) {
	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(FontGap10)

	entries := slices.DeleteFunc(slices.Clone(data), func(datum InfoData) bool { return datum.Value == "" })
	if len(entries) == 0 {
		return
	}

	// each text is measured once: the widest name and value set the columns, the text of an entry with more lines its row's lines
	var maxNameWidth, maxValueWidth float64
	var widestName, widestValue, lineCount int
	rowLines := make([]int, len(entries))
	for i, entry := range entries {
		nameWidth, nameLines := textExtent(pdfGen, entry.Name)
		valueWidth, valueLines := textExtent(pdfGen, entry.Value)
		if nameWidth > maxNameWidth {
			maxNameWidth, widestName = nameWidth, i
		}
		if valueWidth > maxValueWidth {
			maxValueWidth, widestValue = valueWidth, i
		}
		rowLines[i] = max(nameLines, valueLines)
		lineCount += rowLines[i]
	}

	const gapNameValue = 2
	const blockWidth = MetaInfoStopX - MetaInfoStartX
	if width := maxNameWidth + gapNameValue + maxValueWidth; width > blockWidth {
		pdfGen.SetError(fmt.Errorf("MetaInfo: %w", &FitError{Message: fmt.Sprintf(
			"the info block name %q and value %q are too long for the DIN 5008 info block: side by side they are %.2f mm wide, the block allows %.2f mm",
			entries[widestName].Name, entries[widestValue].Value, width, blockWidth)}))
		return
	}

	if maxLines := linesFitting(pdfGen, MetaInfoStopY-MetaInfoStartY); lineCount > maxLines {
		pdfGen.SetError(fmt.Errorf("MetaInfo: %w", &FitError{Message: fmt.Sprintf(
			"the info block is too long for the DIN 5008 info block: it needs %d lines, the block holds %d", lineCount, maxLines)}))
		return
	}

	// names and values wrap into the width the check above grants them, so they break only at a line break;
	// the value column may reach past the body margin to the block's right edge
	valueX := MetaInfoStartX + maxNameWidth + gapNameValue
	y := MetaInfoStartY
	for i, entry := range entries {
		pdfGen.SetCursor(MetaInfoStartX, y)
		pdfGen.PrintPdfText(entry.Name, "", "L", blockWidth-gapNameValue-maxValueWidth)
		pdfGen.SetUnsafeCursor(valueX, y)
		pdfGen.PrintPdfText(entry.Value, "", "L", blockWidth-gapNameValue-maxNameWidth)
		y += float64(rowLines[i]) * pdfGen.GetLineStep()
	}

	// the text starts on the block's left edge, the line keeps this gap to it
	const lineGap = 1
	pdfGen.DrawLine(MetaInfoStartX-lineGap, MetaInfoStartY, MetaInfoStartX-lineGap, y-FontGap10)
}

// textExtent returns the width of the widest line of text in the current font and its number of lines;
// a line ends at "\n" or "\r\n", and its leading spaces are not printed.
func textExtent(pdfGen *generator.PDFGenerator, text string) (width float64, lines int) {
	textLines := strings.Split(text, "\n")
	for _, line := range textLines {
		width = max(width, pdfGen.ComputeStringLength(strings.TrimLeft(strings.TrimSuffix(line, "\r"), " ")))
	}

	return width, len(textLines)
}

// linesFitting returns the number of lines of the current font size and line gap that fit into height, the last line without its gap.
func linesFitting(pdfGen *generator.PDFGenerator, height float64) int {
	return int((height + pdfGen.GetFontGapY()) / pdfGen.GetLineStep())
}

// joinNonEmpty joins the parts that are not empty, separated by separator.
func joinNonEmpty(separator string, parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), separator)
}

// personName returns the name of the person of address: forename and surname with the title in front of them;
// a title without forename and surname is no name.
func personName(address FullAddress) string {
	name := joinNonEmpty(" ", address.FullForename, address.FullSurname)
	if name == "" {
		return ""
	}

	return joinNonEmpty(" ", address.NameTitle, name)
}

// ReceiverAddress prints the receiver address into the DIN 5008 receiver field, from its top downwards, one line per part;
// a line wider than the field wraps. An address with more lines than the field holds sets a FitError, and nothing is printed.
func ReceiverAddress(pdfGen *generator.PDFGenerator, receiverAddress FullAddress) {
	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(FontGapReceiver)

	address := receiverAddress.Address
	lines := slices.DeleteFunc([]string{
		receiverAddress.CompanyName,
		personName(receiverAddress),
		joinNonEmpty(" ", address.Road, address.HouseNumber),
		address.StreetSupplement,
		joinNonEmpty(" ", address.ZipCode, address.CityName),
		address.Country,
	}, func(line string) bool { return line == "" })

	const fieldWidth = AddressReceiverTextStopX - AddressReceiverTextStartX
	lineCount := 0
	for _, line := range lines {
		lineCount += pdfGen.CountTextLines(line, "", fieldWidth)
	}

	if maxLines := linesFitting(pdfGen, AddressReceiverTextStopY-AddressReceiverTextStartY); lineCount > maxLines {
		pdfGen.SetError(fmt.Errorf("ReceiverAddress: %w", &FitError{Message: fmt.Sprintf(
			"the receiver address is too long for the DIN 5008 receiver field: it needs %d lines, the field holds %d", lineCount, maxLines)}))
		return
	}

	pdfGen.SetCursor(AddressReceiverTextStartX, AddressReceiverTextStartY)
	for _, line := range lines {
		pdfGen.PrintLnPdfText(line, "", "L", fieldWidth)
	}
}

// SenderAddress prints the return address of senderAddress into the DIN 5008 sender field: company and name, then road and place,
// written upwards from the field's bottom; a line wider than the field wraps.
// A return address with more lines than the field holds sets a FitError, and nothing is printed.
// The generator keeps the font size and line gap it had before.
func SenderAddress(pdfGen *generator.PDFGenerator, senderAddress FullAddress) {
	defer pdfGen.SetFontGapY(pdfGen.GetFontGapY())
	defer pdfGen.SetFontSize(pdfGen.GetFontSize())

	pdfGen.SetFontSize(FontSizeSender8)
	pdfGen.SetFontGapY(FontGapSender8)

	address := senderAddress.Address
	lines := slices.DeleteFunc([]string{
		joinNonEmpty(", ", senderAddress.CompanyName, personName(senderAddress)),
		joinNonEmpty(", ", joinNonEmpty(" ", address.Road, address.HouseNumber), address.StreetSupplement, joinNonEmpty(" ", address.ZipCode, address.CityName), address.CountryCode),
	}, func(line string) bool { return line == "" })

	const fieldWidth = AddressSenderTextStopX - AddressSenderTextStartX
	lineCount := 0
	for _, line := range lines {
		lineCount += pdfGen.CountTextLines(line, "", fieldWidth)
	}

	// every line takes one line step above the field's bottom, so the last line keeps the line gap to the receiver field
	const fieldHeight = AddressSenderTextStopY - AddressSenderTextStartY
	if maxLines := int(fieldHeight / pdfGen.GetLineStep()); lineCount > maxLines {
		pdfGen.SetError(fmt.Errorf("SenderAddress: %w", &FitError{Message: fmt.Sprintf(
			"the sender address is too long for the DIN 5008 sender field: its return address needs %d lines, the field holds %d", lineCount, maxLines)}))
		return
	}

	pdfGen.SetCursor(AddressSenderTextStartX, AddressSenderTextStopY-float64(lineCount)*pdfGen.GetLineStep())
	for _, line := range lines {
		pdfGen.PrintLnPdfText(line, "", "L", fieldWidth)
	}
}

// Footer prints the footer of a page: the line above the page number, then content, which prints the footer text up to
// maxFooterHeight and returns the y it starts at, then the line above the footer text. It returns that y.
// Footer runs inside a page break, after which the PDF library restores the font size; the body's line gap Footer restores itself.
func Footer(content func(maxFooterHeight float64) (footerStartY float64), pdfGen *generator.PDFGenerator) (footerStartY float64, err error) {
	const startAtY = Height - MarginPageNumberY

	defer pdfGen.SetFontGapY(pdfGen.GetFontGapY())

	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(FontGapFooter)
	pdfGen.DrawLine(BodyStartX, startAtY, BodyStopX, startAtY)
	pdfGen.SetUnsafeCursor(BodyStartX, startAtY)

	footerStartY = content(startAtY)
	if footerStartY <= BodyStartY || footerStartY > Height {
		return -1, fmt.Errorf("Footer: footer content starts at y %.2f, outside the allowed range (%.2f, %.2f]", footerStartY, BodyStartY, Height)
	}

	pdfGen.DrawLine(BodyStartX, footerStartY-1, BodyStopX, footerStartY-1)

	return footerStartY, nil
}

// pageNumberFontSize is the font size of the page number, in pt.
const pageNumberFontSize = FontSize10

// millimetersPerPoint converts a font size in pt into mm, the unit of the DIN 5008 lengths: 1 pt is 1/72 inch, 1 inch is 25.4 mm.
const millimetersPerPoint = 25.4 / 72

// pageNumberTopY returns the top of the page number line, which ends MarginPageNumberY above the footer starting at footerStartY.
func pageNumberTopY(footerStartY float64) float64 {
	return footerStartY - MarginPageNumberY - pageNumberFontSize*millimetersPerPoint
}

// PageNumberMarginBottom returns the bottom margin that ends the body MarginPageNumberY above the page number line
// PageNumberingCustom prints for a footer starting at footerStartY.
func PageNumberMarginBottom(footerStartY float64) float64 {
	return Height - pageNumberTopY(footerStartY) + MarginPageNumberY
}

func PageNumbering(pdfGen *generator.PDFGenerator, footerStartY float64) {
	PageNumberingCustom("Seite", pdfGen, footerStartY, true)
}

// PageNumberingCustom prints "<prefixText> <page> von <pages>" on every page, right-aligned at the body's right edge and
// ending MarginPageNumberY above the footer starting at footerStartY; with ignoreFirstPage a one-page document gets no page number.
// The page numbers lie below the body, so automatic page breaks are off while they print; the generator keeps its font size.
// A footerStartY outside the footer range (BodyStartY, Height] is an error.
func PageNumberingCustom(prefixText string, pdfGen *generator.PDFGenerator, footerStartY float64, ignoreFirstPage bool) {
	pages := pdfGen.GetTotalNumber()
	if pages == 1 && ignoreFirstPage {
		// if pdf has only one page, no page number is required by DIN 5008 A
		return
	}

	if footerStartY <= BodyStartY || footerStartY > Height {
		pdfGen.SetError(fmt.Errorf("PageNumberingCustom: footerStartY %.2f is outside the footer range (%.2f, %.2f]", footerStartY, BodyStartY, Height))
		return
	}

	pdf := pdfGen.GetPdf()
	autoPageBreak, breakMargin := pdf.GetAutoPageBreak()
	pdf.SetAutoPageBreak(false, breakMargin)
	defer pdf.SetAutoPageBreak(autoPageBreak, breakMargin)
	defer pdfGen.SetFontSize(pdfGen.GetFontSize())

	pdfGen.SetFontSize(pageNumberFontSize)
	for i := 1; i <= pages; i++ {
		pdfGen.GoToPage(i)
		pdfGen.SetUnsafeCursor(BodyStopX, pageNumberTopY(footerStartY))
		pdfGen.PrintPdfText(fmt.Sprintf("%s %d von %d", prefixText, i, pages), "", "R")
	}
}

// contentTextGaps maps each DIN 5008 content text size to its line gap.
var contentTextGaps = map[float64]float64{FontSize10: FontGap10, FontSize11: FontGap11, FontSize12: FontGap12}

// SetContentTextStyle sets the content text size of the configuration (config.Pdf.ContentTextSize) with its DIN 5008 line gap.
// A size that is no DIN 5008 content text size sets an error.
func SetContentTextStyle(pdfGen *generator.PDFGenerator) {
	size := config.Pdf.ContentTextSize
	gap, ok := contentTextGaps[size]
	if !ok {
		pdfGen.SetError(fmt.Errorf("SetContentTextStyle: config.Pdf.ContentTextSize must be 10, 11 or 12, got %g", size))
		return
	}

	pdfGen.SetFontSize(size)
	pdfGen.SetFontGapY(gap)
}

// Body sets the cursor to the start of the DIN 5008 body and the content text style, then prints the body with bodyGenerationFunc.
func Body(pdfGen *generator.PDFGenerator, bodyGenerationFunc func()) {
	pdfGen.SetCursor(BodyStartX, BodyStartY)
	SetContentTextStyle(pdfGen)

	bodyGenerationFunc()
}

// ShowDebugFrame draws the frames of the DIN 5008 fields: letterhead, sender, receiver, info block and the body down to the
// generator's bottom margin.
func ShowDebugFrame(pdfGen *generator.PDFGenerator, logger *zerolog.Logger) {
	logger.Warn().Msg("show debug frames")

	drawFrame(pdfGen, HeaderStartX, HeaderStartY, HeaderStopX, HeaderStopY)
	drawFrame(pdfGen, AddressSenderTextStartX, AddressSenderTextStartY, AddressSenderTextStopX, AddressSenderTextStopY)
	drawFrame(pdfGen, AddressReceiverTextStartX, AddressReceiverTextStartY, AddressReceiverTextStopX, AddressReceiverTextStopY)
	drawFrame(pdfGen, MetaInfoStartX, MetaInfoStartY, MetaInfoStopX, MetaInfoStopY)
	drawFrame(pdfGen, BodyStartX, BodyStartY, BodyStopX, Height-pdfGen.GetMarginBottom())
}

// drawFrame draws the four edges of the rectangle from its top left corner (left, top) to its bottom right corner (right, bottom).
func drawFrame(pdfGen *generator.PDFGenerator, left float64, top float64, right float64, bottom float64) {
	pdfGen.DrawLine(left, top, right, top)
	pdfGen.DrawLine(right, top, right, bottom)
	pdfGen.DrawLine(right, bottom, left, bottom)
	pdfGen.DrawLine(left, bottom, left, top)
}
