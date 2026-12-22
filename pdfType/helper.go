package pdfType

import (
	"SimpleInvoice/generator"
	din5008a "SimpleInvoice/norms/letter/din-5008-a"
	"errors"
	"fmt"
	"net/http"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// generationError returns err, an error of generating document, with the generation step in front. A text of the request
// that does not fit its DIN 5008 field (din5008a.FitError) is the client's error: it becomes a 400 RequestError with the
// FitError's text as client message.
func generationError(document string, err error) error {
	var fitError *din5008a.FitError
	if errors.As(err, &fitError) {
		err = newRequestError(http.StatusBadRequest, nil, "%s", fitError.Message)
	}

	return fmt.Errorf("generate %s PDF: %w", document, err)
}

func germanNumber[T float64 | int](n T) string {
	p := message.NewPrinter(language.German)

	switch fmt.Sprintf("%T", *new(T)) {
	case "float64":
		return p.Sprintf("%.2f", n)
	case "int":
		return p.Sprintf("%d", n)
	default:
		return "GERMAN NUMBER FAILED"
	}
}

// footerColumnGap is the space between two of the three footer columns, in mm.
const footerColumnGap = 5

// footerColumnWidth returns the width of each footer column. The three columns are aligned left, centered and right
// in the printable width, so with this width they keep footerColumnGap apart.
func footerColumnWidth(pdfGen *generator.PDFGenerator) float64 {
	return (pdfGen.GetPrintableWidth() - 2*footerColumnGap) / 3
}

// validateAddress returns an error naming the request field when the address has neither a name nor a company,
// or misses the road, the ZIP code or the city.
func validateAddress(field string, address din5008a.FullAddress) error {
	if address.FullForename == "" && address.FullSurname == "" && address.CompanyName == "" {
		return fmt.Errorf("%s needs a fullForename, fullSurname or companyName", field)
	}
	if address.Address.Road == "" {
		return fmt.Errorf("%s.address.road must not be empty", field)
	}
	if address.Address.ZipCode == "" {
		return fmt.Errorf("%s.address.zipCode must not be empty", field)
	}
	if address.Address.CityName == "" {
		return fmt.Errorf("%s.address.cityName must not be empty", field)
	}

	return nil
}
