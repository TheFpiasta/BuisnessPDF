package pdfType

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/rs/zerolog"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type pdfTypeCase struct {
	name string // the document name the messages use
	new  func(logger *zerolog.Logger) PdfType
}

var pdfTypeCases = []pdfTypeCase{
	{name: "invoice", new: func(logger *zerolog.Logger) PdfType { return NewInvoice(logger) }},
	{name: "delivery note", new: func(logger *zerolog.Logger) PdfType { return NewDeliveryNode(logger) }},
	{name: "table attachment", new: func(logger *zerolog.Logger) PdfType { return NewTableAttachment(logger) }},
}

// failingCloseBody serves a valid JSON body, but fails on Close.
type failingCloseBody struct{ io.Reader }

func (failingCloseBody) Close() error { return errors.New("connection reset while closing") }

func TestSetDataFromRequest_malformedJSONNamesStepAndWrapsJSONError(t *testing.T) {
	for _, tc := range pdfTypeCases {
		t.Run(tc.name, func(t *testing.T) {
			logger := zerolog.Nop()
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{not json"))

			err := tc.new(&logger).SetDataFromRequest(request)

			if err == nil || !strings.HasPrefix(err.Error(), "read "+tc.name+" request: ") {
				t.Fatalf("error %v does not start with the step %q", err, "read "+tc.name+" request")
			}
			var syntaxErr *json.SyntaxError
			if !errors.As(err, &syntaxErr) {
				t.Errorf("error %q does not wrap the *json.SyntaxError", err)
			}
		})
	}
}

func TestSetDataFromRequest_failingBodyCloseIsLoggedWithStep(t *testing.T) {
	for _, tc := range pdfTypeCases {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			logger := zerolog.New(&output)
			request := httptest.NewRequest(http.MethodPost, "/", nil)
			request.Body = failingCloseBody{Reader: strings.NewReader("{}")}

			_ = tc.new(&logger).SetDataFromRequest(request)

			want := "close " + tc.name + " request body: connection reset while closing"
			if !strings.Contains(output.String(), want) {
				t.Errorf("log output does not contain %q: %s", want, output.String())
			}
		})
	}
}

func TestSetDataFromRequest_tableValidationErrorNamesStepAndIsABadRequestWithTheRuleAsClientMessage(t *testing.T) {
	logger := zerolog.Nop()
	body := `{"tableHeader":["a","b","c"],"tableData":[["1","2","3"]],"columnPercentages":[25,25,40]}`
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))

	err := NewTableAttachment(&logger).SetDataFromRequest(request)

	want := "validate table attachment request: sum of columnPercentages must be 100, got 90"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
	var requestError *RequestError
	if !errors.As(err, &requestError) {
		t.Fatalf("error %v is no *RequestError", err)
	}
	if requestError.Status != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", requestError.Status, http.StatusBadRequest)
	}
	if want := "sum of columnPercentages must be 100, got 90"; requestError.ClientMessage != want {
		t.Errorf("client message = %q, want %q", requestError.ClientMessage, want)
	}
}

func TestGeneratePDF_generatorSetupErrorNamesDocument(t *testing.T) {
	// the font files live in the repository root, so from this package directory the generator setup fails in the PDF library
	for _, tc := range pdfTypeCases {
		t.Run(tc.name, func(t *testing.T) {
			logger := zerolog.Nop()

			_, err := tc.new(&logger).GeneratePDF()

			want := "generate " + tc.name + " PDF: NewPDFGenerator: set up PDF with font \"OpenSans\": "
			if err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Errorf("error %v does not start with %q", err, want)
			}
		})
	}
}

func TestGeneratePDF_textTooLongForItsDINFieldIsABadRequestSayingWhatIsTooLong(t *testing.T) {
	t.Chdir("..") // the font files live in the repository root
	invoiceWith := func(change func(d *invoiceRequestData)) PdfType {
		logger := zerolog.Nop()
		invoice := NewInvoice(&logger)
		invoice.data = loadExample[invoiceRequestData](t, "pdfType/pdfInvoiceExample.json")
		invoice.data.SenderInfo.MimeLogoUrl = ""
		change(&invoice.data)
		return invoice
	}
	deliveryNoteWith := func(change func(d *deliveryNodeRequestData)) PdfType {
		logger := zerolog.Nop()
		deliveryNote := NewDeliveryNode(&logger)
		deliveryNote.data = loadExample[deliveryNodeRequestData](t, "pdfType/pdfDeliveryNoteExample.json")
		deliveryNote.data.SenderInfo.MimeLogoUrl = ""
		change(&deliveryNote.data)
		return deliveryNote
	}
	tooWideNumber := strings.Repeat("W", 40)
	longText := strings.Repeat("Lange Strasse ", 30)

	tests := []struct {
		name       string
		document   PdfType
		wantPrefix string   // the start of the error for the log
		wantParts  []string // parts of the text the client gets
	}{
		{
			name:       "invoice customer number wider than the info block",
			document:   invoiceWith(func(d *invoiceRequestData) { d.InvoiceMeta.CustomerNumber = tooWideNumber }),
			wantPrefix: "generate invoice PDF: ",
			wantParts:  []string{`"` + tooWideNumber + `"`, "too long for the DIN 5008 info block"},
		},
		{
			name:       "invoice with more info entries than the info block holds",
			document:   invoiceWith(func(d *invoiceRequestData) { d.InvoiceMeta.CustomMetaData = customMetaData(8) }),
			wantPrefix: "generate invoice PDF: ",
			wantParts:  []string{"info block is too long", "needs 11 lines", "holds 10"},
		},
		{
			name:       "invoice sender address taller than the sender field",
			document:   invoiceWith(func(d *invoiceRequestData) { d.SenderAddress.CompanyName = longText }),
			wantPrefix: "generate invoice PDF: ",
			wantParts:  []string{"sender address is too long for the DIN 5008 sender field"},
		},
		{
			name:       "delivery note customer number wider than the info block",
			document:   deliveryNoteWith(func(d *deliveryNodeRequestData) { d.DeliveryMeta.CustomerNumber = tooWideNumber }),
			wantPrefix: "generate delivery note PDF: ",
			wantParts:  []string{`"` + tooWideNumber + `"`, "too long for the DIN 5008 info block"},
		},
		{
			name:       "delivery note receiver address taller than the receiver field",
			document:   deliveryNoteWith(func(d *deliveryNodeRequestData) { d.ReceiverAddress.Address.Road = longText }),
			wantPrefix: "generate delivery note PDF: ",
			wantParts:  []string{"receiver address is too long for the DIN 5008 receiver field"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdf, err := tt.document.GeneratePDF()

			if pdf != nil {
				t.Errorf("got a PDF together with the error %v", err)
			}
			if err == nil || !strings.HasPrefix(err.Error(), tt.wantPrefix) {
				t.Fatalf("error %v does not start with %q", err, tt.wantPrefix)
			}
			var requestError *RequestError
			if !errors.As(err, &requestError) {
				t.Fatalf("error %v is no *RequestError", err)
			}
			if requestError.Status != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", requestError.Status, http.StatusBadRequest)
			}
			for _, part := range tt.wantParts {
				if !strings.Contains(requestError.ClientMessage, part) {
					t.Errorf("client message %q does not contain %q", requestError.ClientMessage, part)
				}
			}
		})
	}
}

func TestGeneratePDF_generationErrorNamesDocumentAndCause(t *testing.T) {
	t.Chdir("..") // the font files live in the repository root
	logger := zerolog.Nop()

	invoice := NewInvoice(&logger)
	invoice.data.SenderInfo.MimeLogoUrl = "http://[::1"
	deliveryNote := NewDeliveryNode(&logger)
	deliveryNote.data.SenderInfo.MimeLogoUrl = "http://[::1"
	table := NewTableAttachment(&logger)
	table.data = tableAttachmentRequestData{TableHeader: []string{"a", "b"}, ColumnPercentages: []float64{25, 25, 50}}

	tests := []struct {
		name       string
		document   PdfType
		wantPrefix string
		wantURLErr bool
	}{
		// validateData rejects such a URL; data that bypasses it is a fault of the server
		{name: "invoice with unparsable logo URL", document: invoice, wantPrefix: "generate invoice PDF: RegisterLogo: parse logo URL: ", wantURLErr: true},
		{name: "delivery note with unparsable logo URL", document: deliveryNote, wantPrefix: "generate delivery note PDF: RegisterLogo: parse logo URL: ", wantURLErr: true},
		{name: "table attachment with header shorter than columns", document: table, wantPrefix: "generate table attachment PDF: PrintTableHeader: cells has 2 entries, but columnWidth has 3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pdf, err := tt.document.GeneratePDF()

			if err == nil || !strings.HasPrefix(err.Error(), tt.wantPrefix) {
				t.Fatalf("error %v does not start with %q", err, tt.wantPrefix)
			}
			if pdf != nil {
				t.Errorf("got a PDF together with the error %q", err)
			}
			// a fault of the generation is no error in the request
			var requestError *RequestError
			if errors.As(err, &requestError) {
				t.Errorf("error %q is a *RequestError, want a server fault", err)
			}
			var urlErr *url.Error
			if tt.wantURLErr && !errors.As(err, &urlErr) {
				t.Errorf("error %q does not wrap the *url.Error of url.Parse", err)
			}
		})
	}
}
