package pdfType

import (
	"codeberg.org/go-pdf/fpdf"
	"net/http"
)

type PdfType interface {
	SetDataFromRequest(request *http.Request) (err error)
	GeneratePDF() (*fpdf.Fpdf, error)
	LogError(err error)

	validateData() (err error)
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

type pdfMargin struct {
	Left   float64
	Right  float64
	Top    float64
	Bottom float64
}

type FullPersonInfo struct {
	FullForename string `json:"fullForename"`
	FullSurname  string `json:"fullSurname"`
	CompanyName  string `json:"companyName"`
	NameTitle    string `json:"nameTitle"`
	Address      struct {
		Road             string `json:"road"`
		HouseNumber      string `json:"houseNumber"`
		StreetSupplement string `json:"streetSupplement"`
		ZipCode          string `json:"zipCode"`
		CityName         string `json:"cityName"`
		Country          string `json:"country"`
		CountryCode      string `json:"countryCode"`
	} `json:"address"`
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
