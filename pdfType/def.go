package pdfType

import (
	"codeberg.org/go-pdf/fpdf"
	"net/http"
)

type PdfType interface {
	SetDataFromRequest(request *http.Request) (err error)
	GeneratePDF() (*fpdf.Fpdf, error)
}

type PdfMeta struct {
	Font pdfFont
}

type pdfFont struct {
	FontName    string
	SizeDefault float64
	SizeSmall   float64
	SizeLarge   float64
}

type SenderInfo struct {
	Phone         string  `json:"phone"`
	Web           string  `json:"web"`
	Email         string  `json:"email"`
	MimeLogoUrl   string  `json:"mimeLogoUrl"`
	MimeLogoScale float64 `json:"mimeLogoScale"`
	Iban          string  `json:"iban"`
	Bic           string  `json:"bic"`
	TaxNumber     string  `json:"taxNumber"`
	BankName      string  `json:"bankName"`
}
