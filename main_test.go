package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rs/zerolog"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	logger = zerolog.Nop()
	os.Exit(m.Run())
}

func readExample(t *testing.T, path string) map[string]any {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}

	return body
}

func post(t *testing.T, handler http.HandlerFunc, body []byte) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	recorder := httptest.NewRecorder()
	handler(recorder, request)

	return recorder
}

func toJSON(t *testing.T, body map[string]any) []byte {
	t.Helper()

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request body: %v", err)
	}

	return raw
}

func assertPdf(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body: %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}

	if !bytes.HasPrefix(recorder.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("response is not a PDF, body: %.40q", recorder.Body.String())
	}
}

// pageObject matches a page object ("/Type /Page"), but not the page tree ("/Type /Pages").
var pageObject = regexp.MustCompile(`/Type /Page[^s]`)

func assertPageCount(t *testing.T, recorder *httptest.ResponseRecorder, want int) {
	t.Helper()

	got := len(pageObject.FindAll(recorder.Body.Bytes(), -1))
	if got != want {
		t.Fatalf("PDF has %d pages, want %d", got, want)
	}
}

func assertBadRequest(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}

	if strings.TrimSpace(recorder.Body.String()) == "" {
		t.Fatalf("400 response has no error message")
	}
}

func rows(count int, columns int) [][]string {
	var table [][]string
	for r := 0; r < count; r++ {
		var row []string
		for c := 0; c < columns; c++ {
			row = append(row, fmt.Sprintf("Zeile %d Spalte %d äöü ß €", r, c))
		}
		table = append(table, row)
	}
	return table
}

func TestLogError_logsMessageVerbatim(t *testing.T) {
	const message = "sum is 100% wrong, %d %s %v"

	errs := []struct {
		name string
		err  error
		want string
	}{
		{name: "plain error", err: errors.New(message), want: message},
		{name: "wrapped error", err: fmt.Errorf("outer step: %w", errors.New(message)), want: "outer step: " + message},
	}

	for _, e := range errs {
		t.Run(e.name, func(t *testing.T) {
			var output bytes.Buffer
			previous := logger
			logger = zerolog.New(&output)
			t.Cleanup(func() { logger = previous })

			logError(e.err)

			if !strings.Contains(output.String(), e.want) {
				t.Errorf("log output does not contain %q verbatim: %s", e.want, output.String())
			}
		})
	}
}

// captureLog sends the package logger into a buffer for the duration of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var output bytes.Buffer
	previous := logger
	logger = zerolog.New(&output)
	t.Cleanup(func() { logger = previous })

	return &output
}

// localLogoURL serves a small PNG for the duration of the test and returns its URL.
func localLogoURL(t *testing.T) string {
	t.Helper()

	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatalf("encode test logo: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes.Bytes())
	}))
	t.Cleanup(server.Close)

	return server.URL + "/logo.png"
}

// withLogo sets the logo URL of an invoice or delivery note request body.
func withLogo(body map[string]any, logoURL string) map[string]any {
	body["senderInfo"].(map[string]any)["mimeLogoUrl"] = logoURL
	return body
}

func TestExecuteHandler_errorLogNamesRouteAndResponseCarriesCause(t *testing.T) {
	invoiceWithBrokenLogo := string(toJSON(t, withLogo(readExample(t, "pdfType/pdfInvoiceExample.json"), "http://[::1")))

	tests := []struct {
		name       string
		handler    http.HandlerFunc
		path       string
		body       string
		wantStatus int
		wantBody   string // the start of the response body
	}{
		{
			name:       "invalid table request",
			handler:    attachmentTableRequest,
			path:       "/attachment/table",
			body:       `{"tableHeader":["a","b","c"],"tableData":[],"columnPercentages":[25,25,40]}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   "validate table attachment request: sum of columnPercentages must be 100, got 90",
		},
		{
			name:       "invoice generation fails",
			handler:    invoiceRequest,
			path:       "/invoice",
			body:       invoiceWithBrokenLogo,
			wantStatus: http.StatusInternalServerError,
			wantBody:   "generate invoice PDF: MimeImageHeader: parse logo URL: ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := captureLog(t)
			request := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
			recorder := httptest.NewRecorder()

			tt.handler(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
			if !strings.HasPrefix(recorder.Body.String(), tt.wantBody) {
				t.Errorf("response body %q does not start with %q", recorder.Body.String(), tt.wantBody)
			}
			wantLog := "POST " + tt.path + ": " + tt.wantBody
			if !strings.Contains(output.String(), wantLog) {
				t.Errorf("log output does not contain %q: %s", wantLog, output.String())
			}
		})
	}
}

func TestExecuteHandler_requestErrorsAnswerWithTheirStatus(t *testing.T) {
	example := toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json"))
	withUnknownField := readExample(t, "pdfType/tableAttachmentExample.json")
	withUnknownField["logoSvg"] = "https://example.org/logo.png"
	tooLarge := readExample(t, "pdfType/tableAttachmentExample.json")
	tooLarge["tableInfo"] = strings.Repeat("x", 2<<20)

	tests := []struct {
		name        string
		contentType string
		body        []byte
		wantStatus  int
		wantBody    string // the start of the response body
	}{
		{name: "JSON with charset", contentType: "application/json; charset=utf-8", body: example, wantStatus: http.StatusOK, wantBody: "%PDF-"},
		{name: "no Content-Type", body: example, wantStatus: http.StatusOK, wantBody: "%PDF-"},
		{name: "form Content-Type", contentType: "application/x-www-form-urlencoded", body: example, wantStatus: http.StatusUnsupportedMediaType, wantBody: `read table attachment request: Content-Type must be application/json, got "application/x-www-form-urlencoded"`},
		{name: "unknown field", contentType: "application/json", body: toJSON(t, withUnknownField), wantStatus: http.StatusBadRequest, wantBody: `read table attachment request: request body contains unknown field "logoSvg"`},
		{name: "second JSON object", contentType: "application/json", body: append(append([]byte{}, example...), []byte(" {}")...), wantStatus: http.StatusBadRequest, wantBody: "read table attachment request: request body must only contain a single JSON object"},
		{name: "empty body", contentType: "application/json", body: nil, wantStatus: http.StatusBadRequest, wantBody: "read table attachment request: request body must not be empty"},
		{name: "body over 1 MB", contentType: "application/json", body: toJSON(t, tooLarge), wantStatus: http.StatusRequestEntityTooLarge, wantBody: "read table attachment request: request body must not be larger than 1048576 bytes"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/attachment/table", bytes.NewReader(tt.body))
			if tt.contentType != "" {
				request.Header.Set("Content-Type", tt.contentType)
			}
			recorder := httptest.NewRecorder()

			attachmentTableRequest(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d, body: %.120q", recorder.Code, tt.wantStatus, recorder.Body.String())
			}
			if !strings.HasPrefix(recorder.Body.String(), tt.wantBody) {
				t.Errorf("response body %.160q does not start with %q", recorder.Body.String(), tt.wantBody)
			}
		})
	}
}

// failingResponseWriter accepts headers, but every body write fails.
type failingResponseWriter struct{ header http.Header }

func (w *failingResponseWriter) Header() http.Header        { return w.header }
func (w *failingResponseWriter) WriteHeader(statusCode int) {}
func (w *failingResponseWriter) Write([]byte) (int, error) {
	return 0, errors.New("broken pipe")
}

func TestExecuteHandler_failedResponseWriteIsLoggedWithRoute(t *testing.T) {
	output := captureLog(t)
	body := toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json"))
	request := httptest.NewRequest(http.MethodPost, "/attachment/table", bytes.NewReader(body))

	attachmentTableRequest(&failingResponseWriter{header: http.Header{}}, request)

	want := "POST /attachment/table: write PDF response: "
	if !strings.Contains(output.String(), want) || !strings.Contains(output.String(), "broken pipe") {
		t.Errorf("log output does not contain %q with the write error: %s", want, output.String())
	}
}

func TestExampleRequestsReturnPdf(t *testing.T) {
	logoURL := localLogoURL(t)
	tests := []struct {
		name    string
		handler http.HandlerFunc
		example string
		hasLogo bool // the example's logo is replaced by the local test logo
	}{
		{name: "invoice", handler: invoiceRequest, example: "pdfType/pdfInvoiceExample.json", hasLogo: true},
		{name: "delivery note", handler: deliveryNodeRequest, example: "pdfType/pdfDeliveryNoteExample.json", hasLogo: true},
		{name: "table attachment", handler: attachmentTableRequest, example: "pdfType/tableAttachmentExample.json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			example := readExample(t, tt.example)
			if tt.hasLogo {
				example = withLogo(example, logoURL)
			}
			body := toJSON(t, example)
			recorder := post(t, tt.handler, body)

			assertPdf(t, recorder)
			assertPageCount(t, recorder, 1)
		})
	}
}

func TestAttachmentTableRequest_rowCountIndependentOfColumnCount(t *testing.T) {
	tests := []struct {
		name      string
		rowCount  int
		wantPages int // 0 means: more than one page, exact count depends on the layout
	}{
		{name: "no rows", rowCount: 0, wantPages: 1},
		{name: "one row", rowCount: 1, wantPages: 1},
		{name: "five rows", rowCount: 5, wantPages: 1},
		{name: "rows over several pages", rowCount: 80},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := readExample(t, "pdfType/tableAttachmentExample.json")
			body["tableData"] = rows(tt.rowCount, 3)

			recorder := post(t, attachmentTableRequest, toJSON(t, body))

			assertPdf(t, recorder)
			if tt.wantPages > 0 {
				assertPageCount(t, recorder, tt.wantPages)
			} else if pages := len(pageObject.FindAll(recorder.Body.Bytes(), -1)); pages < 2 {
				t.Fatalf("PDF has %d pages, want more than one", pages)
			}
		})
	}
}

func TestAttachmentTableRequest_invalidInputReturnsBadRequest(t *testing.T) {
	tests := []struct {
		name   string
		change func(body map[string]any)
	}{
		{name: "row with more cells than columns", change: func(body map[string]any) {
			body["tableData"] = [][]string{{"a", "b", "c", "d"}, {"e", "f", "g"}}
		}},
		{name: "percentages summing to 90", change: func(body map[string]any) {
			body["columnPercentages"] = []float64{25, 25, 40}
		}},
		{name: "header with fewer cells than columns", change: func(body map[string]any) {
			body["tableHeader"] = []string{"a", "b"}
		}},
		{name: "empty object", change: func(body map[string]any) {
			for key := range body {
				delete(body, key)
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := readExample(t, "pdfType/tableAttachmentExample.json")
			tt.change(body)

			assertBadRequest(t, post(t, attachmentTableRequest, toJSON(t, body)))
		})
	}

	t.Run("malformed JSON", func(t *testing.T) {
		assertBadRequest(t, post(t, attachmentTableRequest, []byte("{not json")))
	})
}
