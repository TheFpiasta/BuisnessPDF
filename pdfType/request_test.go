package pdfType

import (
	"SimpleInvoice/config"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type decodeTarget struct {
	Name     string  `json:"name"`
	Quantity float64 `json:"quantity"`
}

// failingReader fails every read.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("connection reset by peer") }

func TestDecodeJSONRequest_acceptsOneJSONObject(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		want        decodeTarget
	}{
		{name: "no Content-Type", body: `{"name":"Größe ✓","quantity":2.5}`, want: decodeTarget{Name: "Größe ✓", Quantity: 2.5}},
		{name: "application/json", contentType: "application/json", body: `{"name":"a"}`, want: decodeTarget{Name: "a"}},
		{name: "application/json with charset", contentType: "application/json; charset=utf-8", body: `{"name":"a"}`, want: decodeTarget{Name: "a"}},
		{name: "keys in other case", contentType: "application/json", body: `{"Name":"a","QUANTITY":1}`, want: decodeTarget{Name: "a", Quantity: 1}},
		{name: "whitespace after the object", contentType: "application/json", body: "{\"name\":\"a\"}\n  \n", want: decodeTarget{Name: "a"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			if tt.contentType != "" {
				request.Header.Set("Content-Type", tt.contentType)
			}
			var got decodeTarget

			err := decodeJSONRequest(request, &got)

			if err != nil {
				t.Fatalf("decodeJSONRequest() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("decoded %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDecodeJSONRequest_rejectsWithStatusAndMessage(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        io.Reader
		wantStatus  int
		wantMessage string // the start of the error message
		wantCause   func(err error) bool
	}{
		{name: "form Content-Type", contentType: "application/x-www-form-urlencoded", body: strings.NewReader(`{"name":"a"}`), wantStatus: http.StatusUnsupportedMediaType, wantMessage: `Content-Type must be application/json, got "application/x-www-form-urlencoded"`},
		{name: "unparsable Content-Type", contentType: "application/", body: strings.NewReader(`{"name":"a"}`), wantStatus: http.StatusUnsupportedMediaType, wantMessage: `Content-Type must be application/json, got "application/"`},
		{name: "badly-formed JSON", body: strings.NewReader(`{name}`), wantStatus: http.StatusBadRequest, wantMessage: "request body contains badly-formed JSON at position 2: ",
			wantCause: func(err error) bool { var e *json.SyntaxError; return errors.As(err, &e) }},
		{name: "JSON ends in the middle", body: strings.NewReader(`{"name":"a"`), wantStatus: http.StatusBadRequest, wantMessage: "request body contains badly-formed JSON: ",
			wantCause: func(err error) bool { return errors.Is(err, io.ErrUnexpectedEOF) }},
		{name: "wrong value type", body: strings.NewReader(`{"name":"a","quantity":"two"}`), wantStatus: http.StatusBadRequest, wantMessage: `request body contains an invalid value for the "quantity" field at position `,
			wantCause: func(err error) bool { var e *json.UnmarshalTypeError; return errors.As(err, &e) }},
		{name: "unknown field", body: strings.NewReader(`{"name":"a","logoSvg":"x"}`), wantStatus: http.StatusBadRequest, wantMessage: `request body contains unknown field "logoSvg"`},
		{name: "empty body", body: strings.NewReader(""), wantStatus: http.StatusBadRequest, wantMessage: "request body must not be empty"},
		{name: "second JSON object", body: strings.NewReader(`{"name":"a"} {"name":"b"}`), wantStatus: http.StatusBadRequest, wantMessage: "request body must only contain a single JSON object"},
		{name: "text after the JSON object", body: strings.NewReader(`{"name":"a"} trailing`), wantStatus: http.StatusBadRequest, wantMessage: "request body must only contain a single JSON object"},
		{name: "body one byte over 1 MB", body: strings.NewReader(`{"name":"` + strings.Repeat("a", int(config.Request.MaxBodyBytes)) + `"}`), wantStatus: http.StatusRequestEntityTooLarge, wantMessage: "request body must not be larger than 1048576 bytes",
			wantCause: func(err error) bool { var e *http.MaxBytesError; return errors.As(err, &e) }},
		{name: "body cannot be read", body: failingReader{}, wantStatus: http.StatusInternalServerError, wantMessage: "read request body: connection reset by peer"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", tt.body)
			if tt.contentType != "" {
				request.Header.Set("Content-Type", tt.contentType)
			}
			var got decodeTarget

			err := decodeJSONRequest(request, &got)

			var requestError *RequestError
			if !errors.As(err, &requestError) {
				t.Fatalf("error %v is no *RequestError", err)
			}
			if requestError.Status != tt.wantStatus {
				t.Errorf("status = %d, want %d", requestError.Status, tt.wantStatus)
			}
			if !strings.HasPrefix(err.Error(), tt.wantMessage) {
				t.Errorf("error %q does not start with %q", err.Error(), tt.wantMessage)
			}
			if tt.wantCause != nil && !tt.wantCause(err) {
				t.Errorf("error %q does not wrap the cause of the library", err.Error())
			}
		})
	}
}

func TestDecodeJSONRequest_bodyOfExactly1MBIsAccepted(t *testing.T) {
	prefix, suffix := `{"name":"`, `"}`
	body := prefix + strings.Repeat("a", int(config.Request.MaxBodyBytes)-len(prefix)-len(suffix)) + suffix
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	var got decodeTarget

	err := decodeJSONRequest(request, &got)

	if err != nil {
		t.Fatalf("decodeJSONRequest() error = %v for a body of %d bytes", err, len(body))
	}
}

func TestDecodeJSONRequest_bodyLimitComesFromConfig(t *testing.T) {
	previous := config.Request.MaxBodyBytes
	config.Request.MaxBodyBytes = 16
	t.Cleanup(func() { config.Request.MaxBodyBytes = previous })

	t.Run("body of exactly the limit", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"abcde"}`)) // 16 bytes
		var got decodeTarget

		if err := decodeJSONRequest(request, &got); err != nil {
			t.Fatalf("decodeJSONRequest() error = %v for a body of 16 bytes", err)
		}
	})

	t.Run("body one byte over the limit", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"abcdef"}`)) // 17 bytes
		var got decodeTarget

		err := decodeJSONRequest(request, &got)

		var requestError *RequestError
		if !errors.As(err, &requestError) || requestError.Status != http.StatusRequestEntityTooLarge {
			t.Fatalf("error = %v, want a RequestError with status %d", err, http.StatusRequestEntityTooLarge)
		}
		if want := "request body must not be larger than 16 bytes"; !strings.HasPrefix(err.Error(), want) {
			t.Errorf("error %q does not start with %q", err.Error(), want)
		}
	})
}

func TestTemplatesAndExamples_matchTheRequest(t *testing.T) {
	tests := []struct {
		file   string
		target any
	}{
		{file: "pdfInvoiceTemplate.json", target: &invoiceRequestData{}},
		{file: "pdfInvoiceExample.json", target: &invoiceRequestData{}},
		{file: "pdfDeliveryNoteTemplate.json", target: &deliveryNodeRequestData{}},
		{file: "pdfDeliveryNoteExample.json", target: &deliveryNodeRequestData{}},
		{file: "tableAttachmentTemplate.json", target: &tableAttachmentRequestData{}},
		{file: "tableAttachmentExample.json", target: &tableAttachmentRequestData{}},
	}

	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			body, err := os.Open(tt.file)
			if err != nil {
				t.Fatalf("open %s: %v", tt.file, err)
			}
			defer body.Close()
			request := httptest.NewRequest(http.MethodPost, "/", body)
			request.Header.Set("Content-Type", "application/json")

			if err := decodeJSONRequest(request, tt.target); err != nil {
				t.Errorf("%s does not match the request: %v", tt.file, err)
			}
		})
	}
}
