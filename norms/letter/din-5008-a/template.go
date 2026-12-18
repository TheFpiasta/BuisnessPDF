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
		nameLength := pdfGen.ComputeStringLength(datum.Name)
		if nameLength > maxNameLength {
			maxNameLength = nameLength
		}

		valueLength := pdfGen.ComputeStringLength(datum.Value)
		if valueLength > maxValueLength {
			maxValueLength = valueLength
		}
	}

	const gapNameValue = 2
	if width := maxNameLength + gapNameValue + maxValueLength; width > MetaInfoStopX-MetaInfoStartX {
		pdfGen.SetError(fmt.Errorf("MetaInfo: info block is %.2f mm wide (longest name %.2f mm, longest value %.2f mm), DIN 5008 allows %.2f mm", width, maxNameLength, maxValueLength, MetaInfoStopX-MetaInfoStartX))
		return
	}

	pdfGen.SetCursor(MetaInfoStartX, MetaInfoStartY)
	for _, datum := range data {
		pdfGen.PrintLnPdfText(datum.Name, "", "L")
	}

	if _, y := pdfGen.GetCursor(); y-FontGab10 > MetaInfoStopY {
		pdfGen.SetError(fmt.Errorf("MetaInfo: %d info lines end at y %.2f mm, DIN 5008 allows the info block down to y %.2f mm", len(data), y-FontGab10, float64(MetaInfoStopY)))
		return
	}

	pdfGen.SetCursor(MetaInfoStartX+maxNameLength+gapNameValue, MetaInfoStartY)

	for _, datum := range data {
		pdfGen.PrintLnPdfText(datum.Value, "", "L")
	}

	_, y := pdfGen.GetCursor()

	pdfGen.DrawLine(MetaInfoStartX, MetaInfoStartY, MetaInfoStartX, y-FontGab10)
}

func ReceiverAdresse(pdfGen *generator.PDFGenerator, receiverAddress FullAdresse) {
	pdfGen.SetCursor(AddressReceiverTextStartX, AddressReceiverTextStartY)

	pdfGen.SetFontSize(FontSize10)
	pdfGen.SetFontGapY(FontGabSender8)

	if receiverAddress.CompanyName != "" {
		pdfGen.PrintLnPdfText(receiverAddress.CompanyName, "", "L")
	}

	if receiverAddress.FullForename != "" || receiverAddress.FullSurname != "" {
		pdfGen.PrintLnPdfText(fmt.Sprintf("%s %s %s", receiverAddress.NameTitle, receiverAddress.FullForename, receiverAddress.FullSurname), "", "L")
	}

	pdfGen.PrintLnPdfText(fmt.Sprintf("%s %s", receiverAddress.Address.Road, receiverAddress.Address.HouseNumber), "", "L")

	if receiverAddress.Address.StreetSupplement != "" {
		pdfGen.PrintLnPdfText(receiverAddress.Address.StreetSupplement, "", "L")
	}

	pdfGen.PrintLnPdfText(fmt.Sprintf("%s %s", receiverAddress.Address.ZipCode, receiverAddress.Address.CityName), "", "L")

	if receiverAddress.Address.Country != "" {
		pdfGen.PrintLnPdfText(fmt.Sprintf("%s", receiverAddress.Address.Country), "", "L")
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

	pdfGen.SetFontSize(FontSizeSender8)
	pdfGen.SetFontGapY(FontGabSender8)
	pdfGen.PrintPdfText(addressSenderCompanySmall, "", "L")
	pdfGen.PreviousLine(AddressSenderTextStartX)
	pdfGen.PrintPdfText(addressSenderRoadSmall, "", "L")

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
