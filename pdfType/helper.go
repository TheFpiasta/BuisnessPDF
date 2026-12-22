package pdfType

import (
	"SimpleInvoice/generator"
	din5008a "SimpleInvoice/norms/letter/din-5008-a"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// generationError returns err, an error of generating document, with the generation step in front. A text of the request
// that does not fit its DIN 5008 field (din5008a.FitError) is the client's error: it becomes a 400 RequestError with the
// FitError's text as client message. A logo that cannot be used (generator.ImageError) becomes a RequestError of its group:
// 502 or, for a host that timed out, 504 when it could not be loaded, 422 when it is no supported image; the cause only goes to the log.
func generationError(document string, err error) error {
	var fitError *din5008a.FitError
	var imageError *generator.ImageError

	switch {
	case errors.As(err, &fitError):
		err = newRequestError(http.StatusBadRequest, nil, "%s", fitError.Message)
	case errors.As(err, &imageError) && imageError.Reason == generator.ImageNotSupported:
		err = newRequestError(http.StatusUnprocessableEntity, err, "senderInfo.mimeLogoUrl: the logo is not a supported image")
	case errors.As(err, &imageError) && imageError.Reason == generator.ImageTimedOut:
		err = newRequestError(http.StatusGatewayTimeout, err, "senderInfo.mimeLogoUrl: the logo could not be loaded")
	case errors.As(err, &imageError):
		err = newRequestError(http.StatusBadGateway, err, "senderInfo.mimeLogoUrl: the logo could not be loaded")
	}

	return fmt.Errorf("generate %s PDF: %w", document, err)
}

// logoURLRule is the rule a logo URL that is no public URL with a domain name breaks.
const logoURLRule = "senderInfo.mimeLogoUrl must be a public URL with a domain name, like https://example.com/logo.png"

// validateLogo returns an error naming the request field when the logo URL is set but is no public http or https URL
// with a domain name (see isDomainName), or when the logo scale is outside 0 to 1.
func validateLogo(info SenderInfo) error {
	if info.MimeLogoScale < 0 || info.MimeLogoScale > 1 {
		return fmt.Errorf("senderInfo.mimeLogoScale must be from 0 to 1, got %g", info.MimeLogoScale)
	}

	if info.MimeLogoUrl == "" {
		return nil
	}
	logoURL, err := url.Parse(info.MimeLogoUrl)
	if err != nil || (logoURL.Scheme != "http" && logoURL.Scheme != "https") || logoURL.User != nil || !isDomainName(logoURL.Hostname()) {
		return errors.New(logoURLRule)
	}
	if port := logoURL.Port(); port != "" && !isPort(port) {
		return errors.New(logoURLRule)
	}

	return nil
}

// isDomainName reports whether host is a domain name: at least two labels separated by dots, each of 1 to 63 letters, digits
// and hyphens, none starting or ending with a hyphen, and a last label that holds a letter. So no IP address is a domain name.
func isDomainName(host string) bool {
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}

	for _, label := range labels {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, letter := range label {
			if !unicode.IsLetter(letter) && !unicode.IsDigit(letter) && letter != '-' {
				return false
			}
		}
	}

	return strings.ContainsFunc(labels[len(labels)-1], unicode.IsLetter)
}

// isPort reports whether port is a TCP port number from 1 to 65535.
func isPort(port string) bool {
	number, err := strconv.Atoi(port)
	return err == nil && number >= 1 && number <= 65535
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
