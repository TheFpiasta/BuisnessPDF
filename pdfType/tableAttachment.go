package pdfType

import (
	"SimpleInvoice/config"
	"SimpleInvoice/generator"
	din5008a "SimpleInvoice/norms/letter/din-5008-a"
	"fmt"
	"io"
	"net/http"

	"codeberg.org/go-pdf/fpdf"
	"github.com/rs/zerolog"
)

type TableAttachment struct {
	data         tableAttachmentRequestData
	logger       *zerolog.Logger
	pdfGen       *generator.PDFGenerator
	footerStartY float64
}

type tableAttachmentRequestData struct {
	Headline          string     `json:"headline"`
	TableInfo         string     `json:"tableInfo"`
	TableHeader       []string   `json:"tableHeader"`
	TableData         [][]string `json:"tableData"`
	ColumnPercentages []float64  `json:"columnPercentages"`
	PageNumberPrefix  string     `json:"pageNumberPrefix"`
}

func NewTableAttachment(logger *zerolog.Logger) *TableAttachment {
	return &TableAttachment{
		data:         tableAttachmentRequestData{},
		logger:       logger,
		pdfGen:       nil,
		footerStartY: din5008a.Height - 5,
	}
}

func (t *TableAttachment) SetDataFromRequest(request *http.Request) (err error) {
	defer func(Body io.ReadCloser) {
		err := Body.Close()
		if err != nil {
			t.LogError(fmt.Errorf("close table attachment request body: %w", err))
		}
	}(request.Body)

	err = decodeJSONRequest(request, &t.data)
	if err != nil {
		return fmt.Errorf("read table attachment request: %w", err)
	}

	err = t.validateData()
	if err != nil {
		t.data = tableAttachmentRequestData{}
		return fmt.Errorf("validate table attachment request: %w", err)
	}

	return nil
}

func (t *TableAttachment) GeneratePDF() (*fpdf.Fpdf, error) {

	t.logger.Debug().Msg("generate table attachment")

	// the table ends MarginPageNumberY above the page number line printed by din5008a.PageNumberingCustom
	const pageNumberLineHeight = din5008a.FontSize10 * 25.4 / 72 // font size in pt to mm
	pageNumberTopY := t.footerStartY - din5008a.MarginPageNumberY - pageNumberLineHeight

	pdfGen, err := generator.NewPDFGenerator(
		generator.MetaData{
			FontName:         "OpenSans",
			FontGapY:         1.3,
			FontSize:         din5008a.FontSize10,
			MarginLeft:       din5008a.BodyStartX,
			MarginTop:        din5008a.AddressSenderTextStartY,
			MarginRight:      din5008a.Width - din5008a.BodyStopX,
			MarginBottom:     din5008a.Height - pageNumberTopY + din5008a.MarginPageNumberY,
			Unit:             "mm",
			DefaultLineWidth: 0.4,
			DefaultLineColor: generator.Color{R: 162, G: 162, B: 162},
		},
		false,
		t.logger,
		func() {
			if config.Pdf.ShowDebugFrames {
				din5008a.ShowDebugFrame(t.pdfGen, t.logger)
			}
		},
		func(isLastPage bool) {

		},
	)

	if err != nil {
		return nil, fmt.Errorf("generate table attachment PDF: %w", err)
	}

	t.pdfGen = pdfGen
	t.pdfGen.NewPage()

	t.doGenerate()

	if err := t.pdfGen.GetError(); err != nil {
		return nil, fmt.Errorf("generate table attachment PDF: %w", err)
	}

	return t.pdfGen.GetPdf(), nil
}

func (t *TableAttachment) LogError(err error) {
	t.logger.Error().Msg(err.Error())
}

func (t *TableAttachment) validateData() (err error) {
	columnCount := len(t.data.ColumnPercentages)

	// small inaccuracy is allowed, e.g. 3 x 33.33
	var pFull float64
	for i, percentage := range t.data.ColumnPercentages {
		if percentage <= 0 {
			return fmt.Errorf("columnPercentages[%d] must be greater than 0, got %g", i, percentage)
		}
		pFull += percentage
	}
	if pFull < 99.9 || pFull > 100.1 {
		return fmt.Errorf("sum of columnPercentages must be 100, got %g", pFull)
	}

	if len(t.data.TableHeader) != columnCount {
		return fmt.Errorf("tableHeader has %d cells, but columnPercentages defines %d columns", len(t.data.TableHeader), columnCount)
	}

	for i, row := range t.data.TableData {
		if len(row) != columnCount {
			return fmt.Errorf("tableData[%d] has %d cells, but columnPercentages defines %d columns", i, len(row), columnCount)
		}
	}

	return nil
}

func (t *TableAttachment) doGenerate() {

	din5008a.Body(t.pdfGen, func() {
		t.printHeadline()
		t.printTimeInfo()
		t.printTable()
	})

	// the page number is printed below the bottom margin, so it must not trigger an automatic page break
	t.pdfGen.GetPdf().SetAutoPageBreak(false, t.pdfGen.GetMarginBottom())
	din5008a.PageNumberingCustom(t.data.PageNumberPrefix, t.pdfGen, t.footerStartY, false)
}

func (t *TableAttachment) printHeadline() {
	t.pdfGen.SetFontSize(din5008a.FontSize10 + 5)
	x, y := t.pdfGen.GetCursor()

	// the headline starts below the 27 mm letterhead field, at 32 mm like the information block in the DIN 5008 Form A template
	y = din5008a.HeaderStopY + 5
	t.pdfGen.SetCursor(x, y)
	t.pdfGen.PrintLnPdfText(t.data.Headline, "b", "L")
	t.pdfGen.SetFontSize(din5008a.FontSize10)
	t.pdfGen.NewLine(din5008a.BodyStartX)
}

func (t *TableAttachment) printTimeInfo() {
	t.pdfGen.NewLine(din5008a.BodyStartX)
	t.pdfGen.SetFontSize(din5008a.FontSizeSender8)
	t.pdfGen.PrintLnPdfText(t.data.TableInfo, "i", "L")
	t.pdfGen.SetFontSize(din5008a.FontSize10)
}

func (t *TableAttachment) printTable() {
	var columnWidth = getColumnWithFromPercentage(t.pdfGen, t.data.ColumnPercentages)
	var cellAlign []string

	for range t.data.ColumnPercentages {
		cellAlign = append(cellAlign, "LM")
	}

	t.pdfGen.PrintTableHeader(t.data.TableHeader, columnWidth, cellAlign)
	t.pdfGen.PrintTableBody(t.data.TableData, columnWidth, cellAlign)
}
