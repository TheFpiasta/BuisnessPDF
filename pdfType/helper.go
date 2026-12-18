package pdfType

import (
	"SimpleInvoice/generator"
	din5008a "SimpleInvoice/norms/letter/din-5008-a"
	"fmt"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

func getAddressLine(address FullPersonInfo) string {
	var addressSenderSmallText = ""

	addressSenderSmallText += address.CompanyName
	if address.CompanyName != "" && (address.FullForename != "" || address.FullSurname != "") {
		addressSenderSmallText += ", "
	}

	addressSenderSmallText += address.FullForename
	if address.FullSurname != "" {
		addressSenderSmallText += " "
	}
	addressSenderSmallText += address.FullSurname

	addressSenderSmallText += fmt.Sprintf(" - %s %s",
		address.Address.Road,
		address.Address.HouseNumber,
	)

	if address.Address.StreetSupplement != "" {
		addressSenderSmallText += ", "
		addressSenderSmallText += address.Address.StreetSupplement
	}

	addressSenderSmallText += fmt.Sprintf(", %s %s %s",
		address.Address.CountryCode,
		address.Address.ZipCode,
		address.Address.CityName,
	)

	return addressSenderSmallText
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

func getCellWith(pdfGen *generator.PDFGenerator, percent float64) float64 {
	maxSavePrintingWidth, _ := pdfGen.GetPdf().GetPageSize()
	maxSavePrintingWidth = maxSavePrintingWidth - pdfGen.GetMarginLeft() - pdfGen.GetMarginRight()

	return (percent * maxSavePrintingWidth) / 100.0
}

// validateAddress returns an error naming the request field when the address has neither a name nor a company,
// or misses the road, the ZIP code or the city.
func validateAddress(field string, address din5008a.FullAdresse) error {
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
