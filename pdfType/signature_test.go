package pdfType

import (
	din5008a "SimpleInvoice/norms/letter/din-5008-a"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func TestSignatureSection_supplierNameStaysInItsColumn(t *testing.T) {
	// the customer column starts in the middle of the body
	const customerColumnX = (din5008a.BodyStopX-din5008a.BodyStartX)/2 + din5008a.BodyStartX
	// the supplier column holds text up to 5 mm before the customer column
	const columnTextWidth = customerColumnX - din5008a.BodyStartX - 5
	t.Chdir("..") // the font files live in the repository root
	measure := openSansMeasure(t)

	// fillingName is the longest run of words that fits the column, but leaves too little room for the label behind it
	words := strings.Fields("Musterfirma Beratung und Vertrieb von Bueromaterial und Moebeln fuer Bueros GmbH und Co KG Leipzig Dresden")
	var fillingName string
	for n := range words {
		name := strings.Join(words[:n+1], " ")
		if widthOf(measure, name, din5008a.FontSizeSender8, "b") > columnTextWidth {
			break
		}
		fillingName = name
	}
	if widthOf(measure, fillingName+" (Name)", din5008a.FontSizeSender8, "b") <= columnTextWidth {
		t.Fatalf("the name %q leaves room for the label behind it, want a name that does not", fillingName)
	}

	tests := []struct {
		name        string
		companyName string
	}{
		{name: "a short name keeps its label on its line", companyName: "Musterfirma GbR"},
		{name: "a name wider than the column wraps", companyName: strings.Join(words, " ")},
		{name: "a name filling the column moves the label below it", companyName: fillingName},
	}
	logger := zerolog.Nop()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := exampleRequest(t, "pdfType/pdfDeliveryNoteExample.json", func(body map[string]any) {
				body["senderAddress"].(map[string]any)["companyName"] = tt.companyName
			})
			texts := renderedTexts(t, NewDeliveryNode(&logger), request)

			// the signature section is the last body part; its texts lie between the closing text and the footer
			var supplier []shownText
			var customerFound bool
			for _, text := range texts {
				if text.baseline < 150 || text.baseline > 260 {
					continue
				}
				if text.text == "Kunde" {
					customerFound = true
				}
				if text.x < customerColumnX && (text.text == "(Name)" || strings.Contains(tt.companyName, strings.TrimSpace(text.text))) {
					supplier = append(supplier, text)
				}
			}
			if !customerFound || len(supplier) < 2 {
				t.Fatalf("found the customer label %t and supplier texts %+v, want the label and the supplier name with its label", customerFound, supplier)
			}

			var nameWords []string
			for _, text := range supplier {
				style := "b"
				if text.text == "(Name)" {
					style = ""
				} else {
					nameWords = append(nameWords, strings.Fields(text.text)...)
				}
				const tolerance = 0.01 // positions are written rounded to 0.01 pt
				if end := text.x + widthOf(measure, text.text, din5008a.FontSizeSender8, style); end > din5008a.BodyStartX+columnTextWidth+tolerance {
					t.Errorf("supplier text %q ends at x %.2f, less than 5 mm before the customer column starting at %.2f", text.text, end, customerColumnX)
				}
			}
			if strings.Join(nameWords, " ") != tt.companyName {
				t.Errorf("printed supplier name %q, want %q", strings.Join(nameWords, " "), tt.companyName)
			}
		})
	}
}
