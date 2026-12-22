package pdfType

import (
	"SimpleInvoice/config"
	"SimpleInvoice/generator"
	din5008a "SimpleInvoice/norms/letter/din-5008-a"
	"errors"
	"fmt"
	"net/http"

	"codeberg.org/go-pdf/fpdf"
	"github.com/rs/zerolog"
)

type DeliveryNode struct {
	data         deliveryNodeRequestData
	meta         PdfMeta
	logger       *zerolog.Logger
	pdfGen       *generator.PDFGenerator
	footerStartY float64
	logoName     string // the image name of the registered logo, empty without one
}

type deliveryNodeRequestData struct {
	SenderAddress   din5008a.FullAddress `json:"senderAddress"`
	ReceiverAddress din5008a.FullAddress `json:"receiverAddress"`
	SenderInfo      SenderInfo           `json:"senderInfo"`
	DeliveryMeta    struct {
		DeliveryNodeNumber string `json:"deliveryNodeNumber"`
		DeliveryDate       string `json:"deliveryDate"`
		CustomerNumber     string `json:"customerNumber"`
	} `json:"deliveryMeta"`
	DeliveryNodeTexts struct {
		OpeningText  string `json:"openingText"`
		HeadlineText string `json:"headlineText"`
		ClosingText  string `json:"closingText"`
		Agb          string `json:"agb"`
	} `json:"deliveryNodeTexts"`
	DeliveryItems []struct {
		PositionNumber string  `json:"positionNumber"`
		Quantity       float64 `json:"quantity"`
		Description    string  `json:"description"`
		Unit           string  `json:"unit"`
	} `json:"deliveryItems"`
}

func NewDeliveryNode(logger *zerolog.Logger) *DeliveryNode {
	return &DeliveryNode{
		data: deliveryNodeRequestData{},
		meta: PdfMeta{
			Font: pdfFont{
				FontName:  "openSans",
				SizeSmall: din5008a.FontSizeSender8,
				SizeLarge: din5008a.FontSize10 + 5,
			},
		},
		logger: logger,
	}
}

func (d *DeliveryNode) SetDataFromRequest(request *http.Request) (err error) {
	return readRequest(request, d.logger, "delivery note", &d.data, d.validateData)
}

func (d *DeliveryNode) validateData() (err error) {
	if err := validateAddress("senderAddress", d.data.SenderAddress); err != nil {
		return err
	}
	if err := validateAddress("receiverAddress", d.data.ReceiverAddress); err != nil {
		return err
	}
	if err := validateLogo(d.data.SenderInfo); err != nil {
		return err
	}

	if d.data.DeliveryMeta.DeliveryNodeNumber == "" {
		return errors.New("deliveryMeta.deliveryNodeNumber must not be empty")
	}
	if d.data.DeliveryMeta.DeliveryDate == "" {
		return errors.New("deliveryMeta.deliveryDate must not be empty")
	}

	if len(d.data.DeliveryItems) == 0 {
		return errors.New("deliveryItems must contain at least one item")
	}
	for n, item := range d.data.DeliveryItems {
		if item.Description == "" {
			return fmt.Errorf("deliveryItems[%d].description must not be empty", n)
		}
		if item.Quantity <= 0 {
			return fmt.Errorf("deliveryItems[%d].quantity must be greater than 0, got %g", n, item.Quantity)
		}
	}

	return nil
}

func (d *DeliveryNode) GeneratePDF() (*fpdf.Fpdf, error) {
	d.logger.Debug().Msg("generate delivery node")

	pdfGen, err := generator.NewPDFGenerator(
		generator.MetaData{
			FontName:         generator.FontOpenSans,
			FontGapY:         1.3,
			FontSize:         din5008a.FontSize10,
			MarginLeft:       din5008a.BodyStartX,
			MarginTop:        din5008a.AddressSenderTextStartY,
			MarginRight:      din5008a.Width - din5008a.BodyStopX,
			MarginBottom:     0,
			Unit:             "mm",
			DefaultLineWidth: 0.4,
			DefaultLineColor: generator.Color{R: 162, G: 162, B: 162},
		},
		false,
		d.logger,
		func() {
			d.printHeader()
			if config.Pdf.ShowDebugFrames {
				din5008a.ShowDebugFrame(d.pdfGen, d.logger)
			}
		},
		func(isLastPage bool) {
			d.printFooter()
		},
	)

	if err != nil {
		return nil, fmt.Errorf("generate delivery note PDF: %w", err)
	}

	d.pdfGen = pdfGen
	if d.data.SenderInfo.MimeLogoUrl != "" {
		d.logoName = din5008a.RegisterLogo(d.pdfGen, d.data.SenderInfo.MimeLogoUrl)
	}
	d.pdfGen.NewPage()

	d.doGeneratePdf()

	if err := d.pdfGen.GetError(); err != nil {
		return nil, generationError("delivery note", err)
	}

	return d.pdfGen.GetPdf(), nil
}

func (d *DeliveryNode) doGeneratePdf() {
	var infoData []din5008a.InfoData
	infoData = append(infoData, din5008a.InfoData{Name: "Kundennummer:", Value: d.data.DeliveryMeta.CustomerNumber})
	infoData = append(infoData, din5008a.InfoData{Name: "Liefernummer:", Value: d.data.DeliveryMeta.DeliveryNodeNumber})
	infoData = append(infoData, din5008a.InfoData{Name: "Datum:", Value: d.data.DeliveryMeta.DeliveryDate})

	din5008a.FullAddressesAndInfoPart(d.pdfGen, d.data.SenderAddress, d.data.ReceiverAddress, infoData)

	din5008a.Body(d.pdfGen, func() {
		d.printHeadlineAndOpeningText()
		d.printDeliveryTable()
		d.printClosingText()
		d.printSignatureSection()
	})

	din5008a.PageNumbering(d.pdfGen, d.footerStartY)
}

func (d *DeliveryNode) printHeadlineAndOpeningText() {
	//Überschrift
	d.pdfGen.SetFontSize(d.meta.Font.SizeLarge)
	d.pdfGen.PrintLnPdfText(d.data.DeliveryNodeTexts.HeadlineText+" "+d.data.DeliveryMeta.DeliveryNodeNumber, "b", "L")

	//opening
	din5008a.SetContentTextStyle(d.pdfGen)
	d.pdfGen.NewLine(din5008a.BodyStartX)
	d.pdfGen.PrintLnPdfText(d.data.DeliveryNodeTexts.OpeningText, "", "L")
}

func (d *DeliveryNode) printDeliveryTable() {
	var items [][]string

	for _, item := range d.data.DeliveryItems {
		items = append(items,
			[]string{
				item.PositionNumber,
				germanNumber(int(item.Quantity)) + " " + item.Unit,
				item.Description,
				"",
			},
		)
	}

	var headerCells = []string{"Pos", "Anzahl", "Beschreibung", "Notiz"}
	var columnPercent = []float64{7, 18, 40, 35}
	var columnWidth = columnWidthsFromPercentages(d.pdfGen, columnPercent)
	var cellAlign = []string{"LM", "LM", "LM", "LM"}

	d.pdfGen.NewLine(din5008a.BodyStartX)
	din5008a.SetContentTextStyle(d.pdfGen)
	d.pdfGen.PrintTableHeader(headerCells, columnWidth, cellAlign)
	d.pdfGen.PrintTableBody(items, columnWidth, cellAlign, headerCells...)

}

func (d *DeliveryNode) printClosingText() {
	din5008a.SetContentTextStyle(d.pdfGen)
	d.pdfGen.NewLine(din5008a.BodyStartX)
	d.pdfGen.PrintLnPdfText(d.data.DeliveryNodeTexts.Agb, "", "L")
	d.pdfGen.NewLine(din5008a.BodyStartX)
	d.pdfGen.PrintLnPdfText(d.data.DeliveryNodeTexts.ClosingText, "", "L")
}

func (d *DeliveryNode) printSignatureSection() {
	const signatureHeight = 50
	d.pdfGen.NewLine(din5008a.BodyStartX)
	d.pdfGen.NewLine(din5008a.BodyStartX)
	d.pdfGen.NewLine(din5008a.BodyStartX)
	_, y := d.pdfGen.GetCursor()
	var startSignatureSectionOnPosY = y //230
	var startSupplierX = din5008a.BodyStartX
	var startCustomerX = ((din5008a.BodyStopX - din5008a.BodyStartX) / 2) + din5008a.BodyStartX
	var senderSignatureName string

	if d.data.SenderAddress.CompanyName != "" {
		senderSignatureName = d.data.SenderAddress.CompanyName
	} else {
		senderSignatureName = "Lieferant"
	}

	d.printSignaturePart(senderSignatureName, startSupplierX, startSignatureSectionOnPosY)
	d.printSignaturePart("Kunde", startCustomerX, startSignatureSectionOnPosY)

}

func (d *DeliveryNode) printSignaturePart(headText string, startX float64, startY float64) {
	const contentWidth = (din5008a.BodyStopX - din5008a.BodyStartX) / 2
	const marginLeft = 22.5
	const nameLength = contentWidth - marginLeft
	const dateLength = nameLength / 3
	const gapLength = 5
	const signatureLength = (nameLength/3)*2 - gapLength

	var cY float64

	// name
	d.pdfGen.SetCursor(startX, startY)
	d.pdfGen.DrawLine(startX, startY, startX+nameLength, startY)
	_, cY = d.pdfGen.GetCursor()
	d.pdfGen.SetCursor(startX, cY+1)
	d.pdfGen.SetFontSize(d.meta.Font.SizeSmall)
	// the name and its label stay in the column, gapLength away from the next one: the name wraps into the column,
	// and the label moves below the name when it does not fit behind it (measured in the name's bold style, a little wider)
	const textWidth = contentWidth - gapLength
	const nameLabel = "(Name)"
	d.pdfGen.PrintPdfText(headText, "b", "L", textWidth)
	if x, _ := d.pdfGen.GetCursor(); x+d.pdfGen.ComputeStringLength(nameLabel) > startX+textWidth {
		d.pdfGen.NewLine(startX)
	}
	d.pdfGen.PrintLnPdfText(nameLabel, "", "L")

	din5008a.SetContentTextStyle(d.pdfGen)
	d.pdfGen.NewLine(startX)
	d.pdfGen.NewLine(startX)
	d.pdfGen.NewLine(startX)

	//date & signature
	_, cY = d.pdfGen.GetCursor()
	var dateEndX = startX + dateLength
	var signatureStartX = startX + dateLength + gapLength
	var signatureEndX = startX + dateLength + gapLength + signatureLength
	d.pdfGen.DrawLine(startX, cY, dateEndX, cY)
	d.pdfGen.DrawLine(signatureStartX, cY, signatureEndX, cY)
	_, cY = d.pdfGen.GetCursor()
	d.pdfGen.SetCursor(startX, cY+1)
	d.pdfGen.SetFontSize(d.meta.Font.SizeSmall)
	d.pdfGen.PrintPdfText("Datum", "", "L")
	_, cY = d.pdfGen.GetCursor()
	d.pdfGen.SetCursor(signatureStartX, cY)
	d.pdfGen.PrintPdfText("Unterschrift", "", "L")
	d.pdfGen.SetFontSize(din5008a.FontGap10)
}

func (d *DeliveryNode) printFooter() {
	footerStartY, err := din5008a.Footer(d.printFooterContent, d.pdfGen)

	if err != nil {
		d.pdfGen.SetError(err)
	}

	if d.footerStartY == 0 {
		d.footerStartY = footerStartY
	}
}

func (d *DeliveryNode) printFooterContent(maxFooterHeight float64) (footerStartY float64) {
	columns := []struct {
		x     float64
		align string
		value string
	}{
		{x: din5008a.BodyStartX, align: "L", value: d.data.SenderInfo.Web},
		{x: ((din5008a.BodyStopX - din5008a.BodyStartX) / 2) + din5008a.BodyStartX, align: "C", value: d.data.SenderInfo.Phone},
		{x: din5008a.BodyStopX, align: "R", value: d.data.SenderInfo.Email},
	}

	// a value wraps into its column and starts on the footer's second line; the footer has 3 lines
	// and starts higher for a value that needs more, so no line reaches below its bottom line
	textWidth := footerColumnWidth(d.pdfGen)
	const footerLines = 3
	lineCount := footerLines
	for _, column := range columns {
		lineCount = max(lineCount, 1+d.pdfGen.CountTextLines(column.value, "", textWidth))
	}

	d.pdfGen.SetUnsafeCursor(din5008a.BodyStartX, maxFooterHeight)
	for range lineCount {
		d.pdfGen.PreviousLine(din5008a.BodyStartX)
	}
	_, footerStartY = d.pdfGen.GetCursor()

	for _, column := range columns {
		d.pdfGen.SetCursor(column.x, footerStartY)
		d.pdfGen.NewLine(column.x)
		d.pdfGen.PrintPdfText(column.value, "", column.align, textWidth)
	}

	return footerStartY
}

func (d *DeliveryNode) printHeader() {
	if d.logoName != "" {
		din5008a.MimeImageHeader(d.pdfGen, d.logoName, d.data.SenderInfo.MimeLogoScale)
	}
}
