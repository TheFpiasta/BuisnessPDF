package pdfType

import (
	"SimpleInvoice/generator"
	din5008a "SimpleInvoice/norms/letter/din-5008-a"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// generationError returns err, an error of generating document, with the generation step in front. A text of the request
// that does not fit its DIN 5008 field (din5008a.FitError) is the client's error: it becomes a 400 RequestError with the
// FitError's text as client message. A logo that cannot be used (generator.ImageError) becomes a RequestError of its group:
// 400 when its URL is not allowed, 502 or, for a host that timed out, 504 when it could not be loaded, 422 when it is no supported
// image; the cause only goes to the log.
func generationError(document string, err error) error {
	var fitError *din5008a.FitError
	var imageError *generator.ImageError

	switch {
	case errors.As(err, &fitError):
		err = newRequestError(http.StatusBadRequest, nil, "%s", fitError.Message)
	case errors.As(err, &imageError) && imageError.Reason == generator.ImageNotAllowed:
		err = newRequestError(http.StatusBadRequest, err, "senderInfo.mimeLogoUrl is not an allowed logo URL")
	case errors.As(err, &imageError) && imageError.Reason == generator.ImageNotSupported:
		err = newRequestError(http.StatusUnprocessableEntity, err, "senderInfo.mimeLogoUrl: the logo is not a supported image")
	case errors.As(err, &imageError) && imageError.Reason == generator.ImageTimedOut:
		err = newRequestError(http.StatusGatewayTimeout, err, "senderInfo.mimeLogoUrl: the logo could not be loaded")
	case errors.As(err, &imageError):
		err = newRequestError(http.StatusBadGateway, err, "senderInfo.mimeLogoUrl: the logo could not be loaded")
	}

	return fmt.Errorf("generate %s PDF: %w", document, err)
}

// validateLogo returns an error naming the request field when the logo scale is outside 0 to 1 or the logo URL is set but
// cannot be parsed. Which URLs are downloaded is decided by config.Logo.AllowedURLPatterns while generating.
func validateLogo(info SenderInfo) error {
	if info.MimeLogoScale < 0 || info.MimeLogoScale > 1 {
		return fmt.Errorf("senderInfo.mimeLogoScale must be from 0 to 1, got %g", info.MimeLogoScale)
	}

	if _, err := url.Parse(info.MimeLogoUrl); info.MimeLogoUrl != "" && err != nil {
		return errors.New("senderInfo.mimeLogoUrl must be a valid URL")
	}

	return nil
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
