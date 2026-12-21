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

// jsonBodyOfSize returns a body of exactly size bytes that is one valid decodeTarget object.
func jsonBodyOfSize(size int64) string {
	prefix, suffix := `{"name":"`, `"}`
	return prefix + strings.Repeat("a", int(size)-len(prefix)-len(suffix)) + suffix
}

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

func TestDecodeJSONRequest_rejectsWithStatusAndClientMessage(t *testing.T) {
	tests := []struct {
		name              string
		contentType       string
		body              io.Reader
		wantStatus        int
		wantClientMessage string
		wantCause         func(err error) bool
	}{
		{name: "form Content-Type", contentType: "application/x-www-form-urlencoded", body: strings.NewReader(`{"name":"a"}`), wantStatus: http.StatusUnsupportedMediaType, wantClientMessage: `Content-Type must be application/json, got "application/x-www-form-urlencoded"`},
		{name: "unparsable Content-Type", contentType: "application/", body: strings.NewReader(`{"name":"a"}`), wantStatus: http.StatusUnsupportedMediaType, wantClientMessage: `Content-Type must be application/json, got "application/"`},
		{name: "badly-formed JSON", body: strings.NewReader(`{name}`), wantStatus: http.StatusBadRequest, wantClientMessage: "request body contains badly-formed JSON at position 2",
			wantCause: func(err error) bool { var e *json.SyntaxError; return errors.As(err, &e) }},
		{name: "JSON ends in the middle", body: strings.NewReader(`{"name":"a"`), wantStatus: http.StatusBadRequest, wantClientMessage: "request body contains badly-formed JSON",
			wantCause: func(err error) bool { return errors.Is(err, io.ErrUnexpectedEOF) }},
		{name: "wrong value type", body: strings.NewReader(`{"name":"a","quantity":"two"}`), wantStatus: http.StatusBadRequest, wantClientMessage: `request body contains an invalid value for the "quantity" field at position 28`,
			wantCause: func(err error) bool { var e *json.UnmarshalTypeError; return errors.As(err, &e) }},
		{name: "unknown field", body: strings.NewReader(`{"name":"a","logoSvg":"x"}`), wantStatus: http.StatusBadRequest, wantClientMessage: `request body contains unknown field "logoSvg"`},
		{name: "empty body", body: strings.NewReader(""), wantStatus: http.StatusBadRequest, wantClientMessage: "request body must not be empty"},
		{name: "second JSON object", body: strings.NewReader(`{"name":"a"} {"name":"b"}`), wantStatus: http.StatusBadRequest, wantClientMessage: "request body must only contain a single JSON object"},
		{name: "text after the JSON object", body: strings.NewReader(`{"name":"a"} trailing`), wantStatus: http.StatusBadRequest, wantClientMessage: "request body must only contain a single JSON object"},
		{name: "unfinished JSON after the JSON object", body: strings.NewReader(`{"name":"a"} {"name":`), wantStatus: http.StatusBadRequest, wantClientMessage: "request body must only contain a single JSON object"},
		{name: "object with an unknown field after the JSON object", body: strings.NewReader(`{"name":"a"} {"logoSvg":"x"}`), wantStatus: http.StatusBadRequest, wantClientMessage: "request body must only contain a single JSON object"},
		{name: "array after the JSON object", body: strings.NewReader(`{"name":"a"} []`), wantStatus: http.StatusBadRequest, wantClientMessage: "request body must only contain a single JSON object"},
		{name: "body one byte over 1 MB", body: strings.NewReader(jsonBodyOfSize(config.Request.MaxBodyBytes + 1)), wantStatus: http.StatusRequestEntityTooLarge, wantClientMessage: "request body must not be larger than 1048576 bytes",
			wantCause: func(err error) bool { var e *http.MaxBytesError; return errors.As(err, &e) }},
		{name: "spaces after the JSON object cross 1 MB", body: strings.NewReader(`{"name":"a"}` + strings.Repeat(" ", int(config.Request.MaxBodyBytes))), wantStatus: http.StatusRequestEntityTooLarge, wantClientMessage: "request body must not be larger than 1048576 bytes",
			wantCause: func(err error) bool { var e *http.MaxBytesError; return errors.As(err, &e) }},
		{name: "second JSON object crosses 1 MB", body: strings.NewReader(`{"name":"a"} ` + jsonBodyOfSize(config.Request.MaxBodyBytes)), wantStatus: http.StatusRequestEntityTooLarge, wantClientMessage: "request body must not be larger than 1048576 bytes",
			wantCause: func(err error) bool { var e *http.MaxBytesError; return errors.As(err, &e) }},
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
			if requestError.ClientMessage != tt.wantClientMessage {
				t.Errorf("client message = %q, want %q", requestError.ClientMessage, tt.wantClientMessage)
			}
			if !strings.HasPrefix(err.Error(), tt.wantClientMessage) {
				t.Errorf("error %q for the log does not start with the client message %q", err.Error(), tt.wantClientMessage)
			}
			if tt.wantCause != nil && !tt.wantCause(err) {
				t.Errorf("error %q does not wrap the cause of the library", err.Error())
			}
		})
	}
}

func TestDecodeJSONRequest_unreadableBodyIsABadRequestWithAGenericClientMessage(t *testing.T) {
	tests := []struct {
		name string
		body io.Reader
	}{
		{name: "read fails at the start", body: failingReader{}},
		{name: "read fails after the JSON object", body: io.MultiReader(strings.NewReader(`{"name":"a"}`), failingReader{})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", tt.body)
			var got decodeTarget

			err := decodeJSONRequest(request, &got)

			var requestError *RequestError
			if !errors.As(err, &requestError) {
				t.Fatalf("error %v is no *RequestError", err)
			}
			if requestError.Status != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", requestError.Status, http.StatusBadRequest)
			}
			if want := "request body could not be read"; requestError.ClientMessage != want {
				t.Errorf("client message = %q, want %q", requestError.ClientMessage, want)
			}
			if want := "request body could not be read: connection reset by peer"; err.Error() != want {
				t.Errorf("error = %q, want %q for the log", err.Error(), want)
			}
		})
	}
}

func TestDecodeJSONRequest_unknownFieldErrorOfEncodingJSONStartsWithThePrefixItIsRecognizedBy(t *testing.T) {
	// encoding/json has no error type for an unknown field, so decodeError recognizes it by its message
	decoder := json.NewDecoder(strings.NewReader(`{"logoSvg":"x"}`))
	decoder.DisallowUnknownFields()

	err := decoder.Decode(&decodeTarget{})

	if err == nil || !strings.HasPrefix(err.Error(), unknownFieldPrefix) {
		t.Fatalf("encoding/json error = %v, want one starting with %q", err, unknownFieldPrefix)
	}
}

func TestDecodeJSONRequest_bodyOfExactly1MBIsAccepted(t *testing.T) {
	body := jsonBodyOfSize(config.Request.MaxBodyBytes)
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
		if want := "request body must not be larger than 16 bytes"; requestError.ClientMessage != want {
			t.Errorf("client message = %q, want %q", requestError.ClientMessage, want)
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
