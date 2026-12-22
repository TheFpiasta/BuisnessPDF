package din5008a

import (
	"SimpleInvoice/generator"
	"fmt"
	"net/url"

	"github.com/rs/zerolog"
)

type InfoData struct {
	Name  string
	Value string
}

func FullAddressesAndInfoPart(pdfGen *generator.PDFGenerator, senderInfo FullAdresse, receiverAddress FullAdresse, data []InfoData) {
	SenderAdresse(pdfGen, senderInfo)
	ReceiverAdresse(pdfGen, receiverAddress)
	MetaInfo(pdfGen, data)
}

func MimeImageHeader(pdfGen *generator.PDFGenerator, strUrl string) {
	urlStruct, err := url.Parse(strUrl)
	if err != nil {
		pdfGen.SetError(fmt.Errorf("MimeImageHeader: parse logo URL: %w", err))
		return
	}
	const marginRight = Width - MetaInfoStopX
	const marginTop = 5.

	const startX = HeaderStopX - marginRight
	const startY = HeaderStartY + marginTop
	const maxImageHeight = HeaderStopY - marginTop

	pdfGen.SetUnsafeCursor(startX, startY)

	if !pdfGen.ImageIsRegistered(urlStruct.String()) {
		pdfGen.RegisterMimeImageToPdf(urlStruct)
	}

	_, imgHeight := pdfGen.GetRegisteredImageExtent(urlStruct.String())

	scale := maxImageHeight / imgHeight
	pdfGen.PlaceRegisteredImageOnPage(urlStruct.String(), "R", scale)
}

func MetaInfo(pdfGen *generator.PDFGenerator, data []InfoData) {
	var maxNameLength = 0.
	var maxValueLength = 0.

	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(FontGab10)

	for _, datum := range data {
		maxNameLength = max(maxNameLength, pdfGen.ComputeStringLength(datum.Name))
		maxValueLength = max(maxValueLength, pdfGen.ComputeStringLength(datum.Value))
	}

	const gapNameValue = 2
	const blockWidth = MetaInfoStopX - MetaInfoStartX
	if width := maxNameLength + gapNameValue + maxValueLength; width > blockWidth {
		pdfGen.SetError(fmt.Errorf("MetaInfo: info block is %.2f mm wide (longest name %.2f mm, longest value %.2f mm), DIN 5008 allows %.2f mm", width, maxNameLength, maxValueLength, blockWidth))
		return
	}

	// names and values wrap into the width the check above grants them, which may reach past the body margin to the block's
	// right edge, so every entry stays one line and each value stays next to its name
	pdfGen.SetCursor(MetaInfoStartX, MetaInfoStartY)
	for _, datum := range data {
		pdfGen.PrintLnPdfText(datum.Name, "", "L", blockWidth-gapNameValue-maxValueLength)
	}

	if _, y := pdfGen.GetCursor(); y-FontGab10 > MetaInfoStopY {
		pdfGen.SetError(fmt.Errorf("MetaInfo: %d info lines end at y %.2f mm, DIN 5008 allows the info block down to y %.2f mm", len(data), y-FontGab10, float64(MetaInfoStopY)))
		return
	}

	pdfGen.SetCursor(MetaInfoStartX+maxNameLength+gapNameValue, MetaInfoStartY)

	for _, datum := range data {
		pdfGen.PrintLnPdfText(datum.Value, "", "L", blockWidth-gapNameValue-maxNameLength)
	}

	_, y := pdfGen.GetCursor()

	// the text starts on the block's left edge, the line keeps this gap to it
	const lineGap = 1
	pdfGen.DrawLine(MetaInfoStartX-lineGap, MetaInfoStartY, MetaInfoStartX-lineGap, y-FontGab10)
}

func ReceiverAdresse(pdfGen *generator.PDFGenerator, receiverAddress FullAdresse) {
	pdfGen.SetCursor(AddressReceiverTextStartX, AddressReceiverTextStartY)

	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(FontGabSender8)

	var lines []string

	if receiverAddress.CompanyName != "" {
		lines = append(lines, receiverAddress.CompanyName)
	}

	if receiverAddress.FullForename != "" || receiverAddress.FullSurname != "" {
		lines = append(lines, fmt.Sprintf("%s %s %s", receiverAddress.NameTitle, receiverAddress.FullForename, receiverAddress.FullSurname))
	}

	lines = append(lines, fmt.Sprintf("%s %s", receiverAddress.Address.Road, receiverAddress.Address.HouseNumber))

	if receiverAddress.Address.StreetSupplement != "" {
		lines = append(lines, receiverAddress.Address.StreetSupplement)
	}

	lines = append(lines, fmt.Sprintf("%s %s", receiverAddress.Address.ZipCode, receiverAddress.Address.CityName))

	if receiverAddress.Address.Country != "" {
		lines = append(lines, fmt.Sprintf("%s", receiverAddress.Address.Country))
	}

	// every line wraps inside the receiver field, and all of them have to fit its height
	const fieldWidth = AddressReceiverTextStopX - AddressReceiverTextStartX
	lineCount := 0
	for _, line := range lines {
		lineCount += pdfGen.CountTextLines(line, "", fieldWidth)
	}

	if height := float64(lineCount)*pdfGen.GetLineStep() - pdfGen.GetFontGapY(); height > AddressReceiverTextStopY-AddressReceiverTextStartY {
		pdfGen.SetError(fmt.Errorf("ReceiverAdresse: the address needs %d lines, %.2f mm, the DIN 5008 receiver field is %.2f mm high", lineCount, height, AddressReceiverTextStopY-AddressReceiverTextStartY))
		return
	}

	for _, line := range lines {
		pdfGen.PrintLnPdfText(line, "", "L", fieldWidth)
	}
}

func SenderAdresse(pdfGen *generator.PDFGenerator, senderInfo FullAdresse) {

	var addressSenderCompanySmall = ""

	if senderInfo.CompanyName != "" {
		addressSenderCompanySmall += fmt.Sprintf("%s", senderInfo.CompanyName)

		if senderInfo.FullForename != "" || senderInfo.FullSurname != "" {
			addressSenderCompanySmall += ", "
		}
	}

	if senderInfo.NameTitle != "" && (senderInfo.FullForename != "" || senderInfo.FullSurname != "") {
		addressSenderCompanySmall += fmt.Sprintf("%s ", senderInfo.NameTitle)
	}

	if senderInfo.FullForename != "" {
		addressSenderCompanySmall += fmt.Sprintf("%s ", senderInfo.FullForename)
	}
	if senderInfo.FullSurname != "" {
		addressSenderCompanySmall += fmt.Sprintf("%s ", senderInfo.FullSurname)
	}

	var addressSenderRoadSmall = ""

	addressSenderRoadSmall += fmt.Sprintf("%s %s",
		senderInfo.Address.Road,
		senderInfo.Address.HouseNumber,
	)

	if senderInfo.Address.StreetSupplement != "" {
		addressSenderRoadSmall += fmt.Sprintf(", %s", senderInfo.Address.StreetSupplement)
	}

	addressSenderRoadSmall += fmt.Sprintf(", %s %s",
		senderInfo.Address.ZipCode,
		senderInfo.Address.CityName,
	)

	if senderInfo.Address.CountryCode != "" {
		addressSenderRoadSmall += fmt.Sprintf(", %s", senderInfo.Address.CountryCode)
	}

	pdfGen.SetCursor(AddressSenderTextStartX, AddressSenderTextStopY)
	pdfGen.PreviousLine(AddressSenderTextStartX)
	_, lastLineY := pdfGen.GetCursor()

	pdfGen.SetFontSize(FontSizeSender8)
	pdfGen.SetFontGapY(FontGabSender8)

	// both texts wrap inside the sender field; together they end on the last line, and they have to fit the field's height
	const fieldWidth = AddressSenderTextStopX - AddressSenderTextStartX
	lineCount := pdfGen.CountTextLines(addressSenderRoadSmall, "", fieldWidth) + pdfGen.CountTextLines(addressSenderCompanySmall, "", fieldWidth)
	firstLineY := lastLineY - float64(lineCount-1)*pdfGen.GetLineStep()

	if firstLineY < AddressSenderTextStartY {
		pdfGen.SetError(fmt.Errorf("SenderAdresse: the return address needs %d lines, they would start at y %.2f, above the DIN 5008 sender field starting at y %.2f", lineCount, firstLineY, float64(AddressSenderTextStartY)))
	} else {
		pdfGen.SetCursor(AddressSenderTextStartX, firstLineY)
		pdfGen.PrintLnPdfText(addressSenderRoadSmall, "", "L", fieldWidth)
		pdfGen.PrintPdfText(addressSenderCompanySmall, "", "L", fieldWidth)
	}

	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(FontGab10)
}

func Footer(content func(maxFooterHeight float64) (footerStartY float64), pdfGen *generator.PDFGenerator) (footerStartY float64, err error) {
	const startAtY = Height - MarginPageNumberY

	footerStartY = Height

	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(FontGabReceiver8)
	pdfGen.DrawLine(BodyStartX, startAtY, BodyStopX, startAtY)
	pdfGen.SetUnsafeCursor(BodyStartX, startAtY)

	footerStartY = content(startAtY)
	if footerStartY <= BodyStartY || footerStartY > Height {
		return -1, fmt.Errorf("Footer: footer content starts at y %.2f, outside the allowed range (%.2f, %.2f]", footerStartY, BodyStartY, Height)
	}

	pdfGen.DrawLine(BodyStartX, footerStartY-1, BodyStopX, footerStartY-1)

	return footerStartY, nil
}

func PageNumbering(pdfGen *generator.PDFGenerator, footerStartY float64) {
	PageNumberingCustom("Seite", pdfGen, footerStartY, true)
}

func PageNumberingCustom(prefixText string, pdfGen *generator.PDFGenerator, footerStartY float64, ignoreFirstPage bool) {
	if pdfGen.GetTotalNumber() == 1 && ignoreFirstPage {
		// if pdf has only one page, no page number is required by DIN 5008 A
		return
	}

	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(0)

	pages := pdfGen.GetTotalNumber()

	for i := 1; i <= pages; i++ {
		pdfGen.GoToPage(i)
		pdfGen.SetUnsafeCursor(BodyStopX, footerStartY-MarginPageNumberY)
		pdfGen.PreviousLine(BodyStopX)
		text := fmt.Sprintf("%s %d von %d", prefixText, i, pages)
		pdfGen.PrintPdfText(text, "", "R")
	}

	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(FontGab10)
}

func Body(pdfGen *generator.PDFGenerator, bodyGenerationFunc func()) {
	pdfGen.SetCursor(BodyStartX, BodyStartY)
	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(FontGab10)

	bodyGenerationFunc()
}

func ShowDebugFrame(pdfGen *generator.PDFGenerator, logger *zerolog.Logger) {
	logger.Warn().Msg("show debug frames")
	pdfGen.DrawLine(HeaderStartX, HeaderStopY, HeaderStopX, HeaderStopY)

	pdfGen.DrawLine(AddressSenderTextStartX, AddressSenderTextStartY, AddressSenderTextStartX, AddressSenderTextStopY)
	pdfGen.DrawLine(AddressSenderTextStartX, AddressSenderTextStopY, AddressSenderTextStopX, AddressSenderTextStopY)
	pdfGen.DrawLine(AddressSenderTextStopX, AddressSenderTextStartY, AddressSenderTextStopX, AddressSenderTextStopY)

	pdfGen.DrawLine(AddressReceiverTextStartX, AddressReceiverTextStartY, AddressReceiverTextStartX, AddressReceiverTextStopY)
	pdfGen.DrawLine(AddressReceiverTextStartX, AddressReceiverTextStopY, AddressReceiverTextStopX, AddressReceiverTextStopY)
	pdfGen.DrawLine(AddressReceiverTextStopX, AddressReceiverTextStartY, AddressReceiverTextStopX, AddressReceiverTextStopY)

	pdfGen.DrawLine(MetaInfoStartX, MetaInfoStartY, MetaInfoStopX, MetaInfoStartY)
	pdfGen.DrawLine(MetaInfoStartX, MetaInfoStopY, MetaInfoStopX, MetaInfoStopY)
	pdfGen.DrawLine(MetaInfoStartX, MetaInfoStartY, MetaInfoStartX, MetaInfoStopY)
	pdfGen.DrawLine(MetaInfoStopX, MetaInfoStartY, MetaInfoStopX, MetaInfoStopY)

	pdfGen.DrawLine(BodyStartX, BodyStartY, BodyStopX, BodyStartY)
	pdfGen.DrawLine(BodyStartX, BodyStartY, BodyStartX, Height-10)
	pdfGen.DrawLine(BodyStopX, BodyStartY, BodyStopX, Height-10)
}
