package main

import (
	"SimpleInvoice/config"
	"SimpleInvoice/pdfHandler"
	"SimpleInvoice/pdfType"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

// the handlers of the three routes, generating on a queue with the configured workers and size
var invoiceRequest, deliveryNodeRequest, attachmentTableRequest http.HandlerFunc

func TestMain(m *testing.M) {
	logger = zerolog.Nop()

	queue, err := pdfHandler.StartGenerationQueue(config.Queue.Workers, config.Queue.Size)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	invoiceRequest = pdfHandler.ForDocument(queue, &logger, pdfType.NewInvoice)
	deliveryNodeRequest = pdfHandler.ForDocument(queue, &logger, pdfType.NewDeliveryNode)
	attachmentTableRequest = pdfHandler.ForDocument(queue, &logger, pdfType.NewTableAttachment)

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
			output := captureLog(t)

			logError(e.err)

			if !strings.Contains(output.String(), e.want) {
				t.Errorf("log output does not contain %q verbatim: %s", e.want, output.String())
			}
		})
	}
}

// keepLogger restores the package logger after the test.
func keepLogger(t *testing.T) {
	t.Helper()

	previous := logger
	t.Cleanup(func() { logger = previous })
}

// logFileName is a log file name with the start time down to the millisecond, e.g. 2026-12-21_15-04-05-123.log.
var logFileName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2}-\d{3}\.log$`)

func TestInitLogger_writesIntoATimestampedFileInsideTheLogDirectory(t *testing.T) {
	for _, logDir := range []string{"logs", "logs/", filepath.Join("var", "log", "invoice")} {
		t.Run(logDir, func(t *testing.T) {
			keepLogger(t)
			workingDirectory := t.TempDir()
			t.Chdir(workingDirectory)

			if err := initLogger(0, logDir); err != nil {
				t.Fatalf("initLogger() error = %v", err)
			}
			logger.Error().Msg("probe line")

			entries, err := os.ReadDir(logDir)
			if err != nil {
				t.Fatalf("read log directory: %v", err)
			}
			if len(entries) != 1 || !logFileName.MatchString(entries[0].Name()) {
				t.Fatalf("log directory holds %v, want one file named like 2026-12-21_15-04-05-123.log", entries)
			}
			content, err := os.ReadFile(filepath.Join(logDir, entries[0].Name()))
			if err != nil {
				t.Fatalf("read log file: %v", err)
			}
			if !strings.Contains(string(content), "probe line") {
				t.Errorf("log file does not contain the logged line: %q", content)
			}
			if topLevel, _ := os.ReadDir(workingDirectory); len(topLevel) != 1 {
				t.Errorf("working directory holds %v, want only the log directory", topLevel)
			}
		})
	}
}

func TestInitLogger_logDirectoryThatCannotBeCreatedIsAnError(t *testing.T) {
	keepLogger(t)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatalf("create file: %v", err)
	}

	err := initLogger(0, filepath.Join(blocked, "logs"))

	if err == nil || !strings.HasPrefix(err.Error(), "init logger: ") || !strings.Contains(err.Error(), blocked) {
		t.Errorf("error = %v, want an init logger error naming %s", err, blocked)
	}
}

func TestInitLogger_logFileThatCannotBeCreatedIsAnError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write into a read-only directory")
	}
	keepLogger(t)
	readOnly := filepath.Join(t.TempDir(), "logs")
	if err := os.Mkdir(readOnly, 0o500); err != nil {
		t.Fatalf("create read-only directory: %v", err)
	}

	err := initLogger(0, readOnly)

	if err == nil || !strings.HasPrefix(err.Error(), "init logger: open "+readOnly+string(filepath.Separator)) || !errors.Is(err, os.ErrPermission) {
		t.Errorf("error = %v, want an init logger error opening a file in %s with the permission cause", err, readOnly)
	}
}

func TestInitLogger_levelFromTheConfiguredNumber(t *testing.T) {
	tests := []struct {
		loggingLevel int
		want         zerolog.Level
	}{
		{loggingLevel: -1, want: zerolog.TraceLevel},
		{loggingLevel: 0, want: zerolog.DebugLevel},
		{loggingLevel: 1, want: zerolog.InfoLevel},
		{loggingLevel: 2, want: zerolog.WarnLevel},
		{loggingLevel: 3, want: zerolog.ErrorLevel},
		{loggingLevel: 4, want: zerolog.FatalLevel},
		{loggingLevel: 5, want: zerolog.PanicLevel},
		{loggingLevel: 6, want: zerolog.ErrorLevel},
		{loggingLevel: 7, want: zerolog.ErrorLevel},
		{loggingLevel: -2, want: zerolog.ErrorLevel},
		{loggingLevel: 200, want: zerolog.ErrorLevel},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.loggingLevel), func(t *testing.T) {
			keepLogger(t)

			if err := initLogger(tt.loggingLevel, ""); err != nil {
				t.Fatalf("initLogger() error = %v", err)
			}

			if got := logger.GetLevel(); got != tt.want {
				t.Errorf("level = %v, want %v", got, tt.want)
			}
		})
	}
}

// captureLog sends the package logger into a buffer for the duration of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	keepLogger(t)
	var output bytes.Buffer
	logger = zerolog.New(&output)

	return &output
}

// roundTripFunc is an http.RoundTripper that answers every request with its function.
type roundTripFunc func(request *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// localLogoURL returns the URL of a small PNG logo whose fetch is allowed and answered inside the process for the duration of the test,
// so no request leaves the app; every other request goes through the transport as before.
func localLogoURL(t *testing.T) string {
	t.Helper()

	const logoHost = "logo.test"
	previousPatterns := config.Logo.AllowedURLPatterns
	config.Logo.AllowedURLPatterns = []string{`https://logo\.test/.*`}
	t.Cleanup(func() { config.Logo.AllowedURLPatterns = previousPatterns })
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatalf("encode test logo: %v", err)
	}
	previous := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Hostname() != logoHost {
			return previous.RoundTrip(request)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": {"image/png"}},
			Body:       io.NopCloser(bytes.NewReader(pngBytes.Bytes())),
			Request:    request,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = previous })

	return "https://" + logoHost + "/logo.png"
}

// withLogo sets the logo URL of an invoice or delivery note request body.
func withLogo(body map[string]any, logoURL string) map[string]any {
	body["senderInfo"].(map[string]any)["mimeLogoUrl"] = logoURL
	return body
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

func TestShowDebugFrames_switchDrawsTheFramesOnEveryPageOfEveryDocumentType(t *testing.T) {
	logoURL := localLogoURL(t)
	multiPageTable := readExample(t, "pdfType/tableAttachmentExample.json")
	multiPageTable["tableData"] = rows(80, 3)

	documents := []struct {
		name    string
		handler http.HandlerFunc
		body    map[string]any
	}{
		{name: "invoice", handler: invoiceRequest, body: withLogo(readExample(t, "pdfType/pdfInvoiceExample.json"), logoURL)},
		{name: "delivery note", handler: deliveryNodeRequest, body: withLogo(readExample(t, "pdfType/pdfDeliveryNoteExample.json"), logoURL)},
		{name: "table attachment over several pages", handler: attachmentTableRequest, body: multiPageTable},
	}

	for _, switchedOn := range []bool{true, false} {
		for _, document := range documents {
			t.Run(fmt.Sprintf("%s, frames %t", document.name, switchedOn), func(t *testing.T) {
				previous := config.Pdf.ShowDebugFrames
				config.Pdf.ShowDebugFrames = switchedOn
				t.Cleanup(func() { config.Pdf.ShowDebugFrames = previous })
				output := captureLog(t)

				recorder := post(t, document.handler, toJSON(t, document.body))

				assertPdf(t, recorder)
				pages := len(pageObject.FindAll(recorder.Body.Bytes(), -1))
				wantFrames := 0
				if switchedOn {
					wantFrames = pages
				}
				if frames := strings.Count(output.String(), "show debug frames"); frames != wantFrames {
					t.Errorf("debug frames drawn %d times on %d pages, want %d", frames, pages, wantFrames)
				}
			})
		}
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
