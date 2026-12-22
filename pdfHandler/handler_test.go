package pdfHandler

import (
	"SimpleInvoice/config"
	"SimpleInvoice/pdfType"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"github.com/rs/zerolog"
)

func TestMain(m *testing.M) {
	// the example requests and the font files live in the repository root
	if err := os.Chdir(".."); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	os.Exit(m.Run())
}

// testHandler returns the handler for the document newDocument creates, generating on its own queue,
// and the buffer its log goes into.
func testHandler[T pdfType.PdfType](t *testing.T, queue *GenerationQueue, newDocument func(logger *zerolog.Logger) T) (http.HandlerFunc, *bytes.Buffer) {
	t.Helper()

	var output bytes.Buffer
	logger := zerolog.New(&output)

	return ForDocument(queue, &logger, newDocument), &output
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

func toJSON(t *testing.T, body map[string]any) []byte {
	t.Helper()

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request body: %v", err)
	}

	return raw
}

func post(t *testing.T, handler http.HandlerFunc, body []byte) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	recorder := httptest.NewRecorder()
	handler(recorder, request)

	return recorder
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

// failingBody fails every read.
type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("connection reset by peer") }

// generationFailed is the whole response body of every server fault.
const generationFailed = "the PDF could not be generated\n"

func TestExecuteHandler_errorLogNamesRouteAndCauseAndResponseOnlyWhatTheClientNeeds(t *testing.T) {
	invoiceWithIPLogo := readExample(t, "pdfType/pdfInvoiceExample.json")
	invoiceWithIPLogo["senderInfo"].(map[string]any)["mimeLogoUrl"] = "http://169.254.169.254/latest/meta-data"
	invoiceWithUnparsableLogo := readExample(t, "pdfType/pdfInvoiceExample.json")
	invoiceWithUnparsableLogo["senderInfo"].(map[string]any)["mimeLogoUrl"] = "http://[::1"
	tooLongNumber := strings.Repeat("W", 40)
	invoiceWithTooLongNumber := readExample(t, "pdfType/pdfInvoiceExample.json")
	invoiceWithTooLongNumber["senderInfo"].(map[string]any)["mimeLogoUrl"] = ""
	invoiceWithTooLongNumber["invoiceMeta"].(map[string]any)["customerNumber"] = tooLongNumber

	tests := []struct {
		name       string
		handler    func(t *testing.T) (http.HandlerFunc, *bytes.Buffer)
		path       string
		body       io.Reader
		wantStatus int
		wantBody   string // the whole response body, or its start with bodyStart
		bodyStart  bool
		wantLog    string
	}{
		{
			name: "invalid table request is answered with the broken rule only",
			handler: func(t *testing.T) (http.HandlerFunc, *bytes.Buffer) {
				return testHandler(t, newTestQueue(t, 1, 1), pdfType.NewTableAttachment)
			},
			path:       "/attachment/table",
			body:       strings.NewReader(`{"tableHeader":["a","b","c"],"tableData":[],"columnPercentages":[25,25,40]}`),
			wantStatus: http.StatusBadRequest,
			wantBody:   "sum of columnPercentages must be 100, got 90\n",
			wantLog:    "POST /attachment/table: validate table attachment request: sum of columnPercentages must be 100, got 90",
		},
		{
			name: "badly-formed JSON is answered without the error text of the JSON library",
			handler: func(t *testing.T) (http.HandlerFunc, *bytes.Buffer) {
				return testHandler(t, newTestQueue(t, 1, 1), pdfType.NewTableAttachment)
			},
			path:       "/attachment/table",
			body:       strings.NewReader(`{name}`),
			wantStatus: http.StatusBadRequest,
			wantBody:   "request body contains badly-formed JSON at position 2\n",
			wantLog:    "POST /attachment/table: read table attachment request: request body contains badly-formed JSON at position 2: invalid character",
		},
		{
			name: "unreadable request body is answered without its cause",
			handler: func(t *testing.T) (http.HandlerFunc, *bytes.Buffer) {
				return testHandler(t, newTestQueue(t, 1, 1), pdfType.NewTableAttachment)
			},
			path:       "/attachment/table",
			body:       failingBody{},
			wantStatus: http.StatusBadRequest,
			wantBody:   "request body could not be read\n",
			wantLog:    "POST /attachment/table: read table attachment request: request body could not be read: connection reset by peer",
		},
		{
			name: "request reading error without a client message is answered as a server fault",
			handler: func(t *testing.T) (http.HandlerFunc, *bytes.Buffer) {
				return testHandler(t, newTestQueue(t, 1, 1), func(logger *zerolog.Logger) internalReadErrorDocument {
					return internalReadErrorDocument{pdfType.NewTableAttachment(logger)}
				})
			},
			path:       "/attachment/table",
			body:       strings.NewReader(`{}`),
			wantStatus: http.StatusInternalServerError,
			wantBody:   generationFailed,
			wantLog:    "POST /attachment/table: open /srv/app/state.json: permission denied",
		},
		{
			name: "invoice logo URL matching no allowed pattern is answered without the patterns",
			handler: func(t *testing.T) (http.HandlerFunc, *bytes.Buffer) {
				return testHandler(t, newTestQueue(t, 1, 1), pdfType.NewInvoice)
			},
			path:       "/invoice",
			body:       bytes.NewReader(toJSON(t, invoiceWithIPLogo)),
			wantStatus: http.StatusBadRequest,
			wantBody:   "senderInfo.mimeLogoUrl is not an allowed logo URL\n",
			wantLog:    "POST /invoice: generate invoice PDF: senderInfo.mimeLogoUrl is not an allowed logo URL: RegisterMimeImageToPdf: image http://169.254.169.254/latest/meta-data is not allowed: it matches none of config.Logo.AllowedURLPatterns",
		},
		{
			name: "invoice logo URL that cannot be parsed is answered with the broken rule",
			handler: func(t *testing.T) (http.HandlerFunc, *bytes.Buffer) {
				return testHandler(t, newTestQueue(t, 1, 1), pdfType.NewInvoice)
			},
			path:       "/invoice",
			body:       bytes.NewReader(toJSON(t, invoiceWithUnparsableLogo)),
			wantStatus: http.StatusBadRequest,
			wantBody:   "senderInfo.mimeLogoUrl must be a valid URL\n",
			wantLog:    "POST /invoice: validate invoice request: senderInfo.mimeLogoUrl must be a valid URL",
		},
		{
			name: "invoice text too long for its DIN 5008 field is answered with what is too long",
			handler: func(t *testing.T) (http.HandlerFunc, *bytes.Buffer) {
				return testHandler(t, newTestQueue(t, 1, 1), pdfType.NewInvoice)
			},
			path:       "/invoice",
			body:       bytes.NewReader(toJSON(t, invoiceWithTooLongNumber)),
			wantStatus: http.StatusBadRequest,
			// "Rechnungsnummer:" is the widest name of the invoice's info block; the widths in mm follow
			wantBody:  fmt.Sprintf("the info block name %q and value %q are too long for the DIN 5008 info block: side by side they are ", "Rechnungsnummer:", tooLongNumber),
			bodyStart: true,
			wantLog:   "POST /invoice: generate invoice PDF: the info block name ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, output := tt.handler(t)
			request := httptest.NewRequest(http.MethodPost, tt.path, tt.body)
			recorder := httptest.NewRecorder()

			handler(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
			if body := recorder.Body.String(); tt.bodyStart && !strings.HasPrefix(body, tt.wantBody) || !tt.bodyStart && body != tt.wantBody {
				t.Errorf("response body = %q, want %q", body, tt.wantBody)
			}
			if !strings.Contains(output.String(), tt.wantLog) {
				t.Errorf("log output does not contain %q: %s", tt.wantLog, output.String())
			}
		})
	}
}

// logoHost is the host of the logo URL whose fetch interceptLogo answers inside the process.
const logoHost = "logo.test"

// interceptLogo answers every request to logoHost inside the process with respond and allows the logo URLs of logoHost,
// for the duration of the test, and returns the URL of the logo; every other request goes through the transport as before.
func interceptLogo(t *testing.T, respond func(request *http.Request) (*http.Response, error)) string {
	t.Helper()

	previousPatterns := config.Logo.AllowedURLPatterns
	config.Logo.AllowedURLPatterns = []string{`https://logo\.test/.*`}
	t.Cleanup(func() { config.Logo.AllowedURLPatterns = previousPatterns })
	previous := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Hostname() == logoHost {
			return respond(request)
		}
		return previous.RoundTrip(request)
	})
	t.Cleanup(func() { http.DefaultTransport = previous })

	return "https://" + logoHost + "/logo.png"
}

// roundTripFunc is an http.RoundTripper that answers every request with its function.
type roundTripFunc func(request *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// logoResponse returns the response to request with status, Content-Type contentType and body.
func logoResponse(request *http.Request, status int, contentType string, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     http.Header{"Content-Type": {contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

func TestExecuteHandler_logoThatCannotBeUsedIsAnsweredInItsGroupWithTheCauseOnlyInTheLog(t *testing.T) {
	tests := []struct {
		name       string
		respond    func(request *http.Request) (*http.Response, error)
		wantStatus int
		wantBody   string
		wantLog    string
	}{
		{
			name: "logo host answers 404",
			respond: func(request *http.Request) (*http.Response, error) {
				return logoResponse(request, http.StatusNotFound, "text/html", "not found"), nil
			},
			wantStatus: http.StatusBadGateway,
			wantBody:   "senderInfo.mimeLogoUrl: the logo could not be loaded\n",
			wantLog:    `POST /invoice: generate invoice PDF: senderInfo.mimeLogoUrl: the logo could not be loaded: RegisterMimeImageToPdf: image https://logo.test/logo.png could not be loaded: host answered "404 Not Found"`,
		},
		{
			name: "logo host is unreachable",
			respond: func(request *http.Request) (*http.Response, error) {
				return nil, errors.New("dial tcp: lookup logo.test: no such host")
			},
			wantStatus: http.StatusBadGateway,
			wantBody:   "senderInfo.mimeLogoUrl: the logo could not be loaded\n",
			wantLog:    "RegisterMimeImageToPdf: image https://logo.test/logo.png could not be loaded: Get \"https://logo.test/logo.png\": dial tcp: lookup logo.test: no such host",
		},
		{
			name: "logo host does not answer in time",
			respond: func(request *http.Request) (*http.Response, error) {
				<-request.Context().Done()
				return nil, request.Context().Err()
			},
			wantStatus: http.StatusGatewayTimeout,
			wantBody:   "senderInfo.mimeLogoUrl: the logo could not be loaded\n",
			wantLog:    "RegisterMimeImageToPdf: image https://logo.test/logo.png timed out: ",
		},
		{
			name: "logo is HTML",
			respond: func(request *http.Request) (*http.Response, error) {
				return logoResponse(request, http.StatusOK, "text/html; charset=utf-8", "<html></html>"), nil
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   "senderInfo.mimeLogoUrl: the logo is not a supported image\n",
			wantLog:    `RegisterMimeImageToPdf: image https://logo.test/logo.png is not a supported image: Content-Type "text/html; charset=utf-8" is neither image/jpeg nor image/png`,
		},
		{
			name: "logo is no readable PNG",
			respond: func(request *http.Request) (*http.Response, error) {
				return logoResponse(request, http.StatusOK, "image/png", "no PNG"), nil
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   "senderInfo.mimeLogoUrl: the logo is not a supported image\n",
			wantLog:    "RegisterMimeImageToPdf: image https://logo.test/logo.png is not a supported image: ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			previous := config.Logo.DownloadTimeout
			config.Logo.DownloadTimeout = 200 * time.Millisecond
			t.Cleanup(func() { config.Logo.DownloadTimeout = previous })
			invoice := readExample(t, "pdfType/pdfInvoiceExample.json")
			invoice["senderInfo"].(map[string]any)["mimeLogoUrl"] = interceptLogo(t, tt.respond)
			handler, output := testHandler(t, newTestQueue(t, 1, 1), pdfType.NewInvoice)

			recorder := httptest.NewRecorder()
			handler(recorder, httptest.NewRequest(http.MethodPost, "/invoice", bytes.NewReader(toJSON(t, invoice))))

			if recorder.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
			if body := recorder.Body.String(); body != tt.wantBody {
				t.Errorf("response body = %q, want %q", body, tt.wantBody)
			}
			// the log is JSON, which writes a quote in a message as \"
			if log := strings.ReplaceAll(output.String(), `\"`, `"`); !strings.Contains(log, tt.wantLog) {
				t.Errorf("log output does not contain %q: %s", tt.wantLog, log)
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
	spacesOverTheLimit := append(append([]byte{}, example...), bytes.Repeat([]byte(" "), 1<<20)...)
	handler, _ := testHandler(t, newTestQueue(t, 1, 1), pdfType.NewTableAttachment)

	tests := []struct {
		name        string
		contentType string
		body        []byte
		wantStatus  int
		wantBody    string // the start of a PDF, the whole body of an error
	}{
		{name: "JSON with charset", contentType: "application/json; charset=utf-8", body: example, wantStatus: http.StatusOK, wantBody: "%PDF-"},
		{name: "no Content-Type", body: example, wantStatus: http.StatusOK, wantBody: "%PDF-"},
		{name: "form Content-Type", contentType: "application/x-www-form-urlencoded", body: example, wantStatus: http.StatusUnsupportedMediaType, wantBody: "Content-Type must be application/json, got \"application/x-www-form-urlencoded\"\n"},
		{name: "unknown field", contentType: "application/json", body: toJSON(t, withUnknownField), wantStatus: http.StatusBadRequest, wantBody: "request body contains unknown field \"logoSvg\"\n"},
		{name: "second JSON object", contentType: "application/json", body: append(append([]byte{}, example...), []byte(" {}")...), wantStatus: http.StatusBadRequest, wantBody: "request body must only contain a single JSON object\n"},
		{name: "empty body", contentType: "application/json", body: nil, wantStatus: http.StatusBadRequest, wantBody: "request body must not be empty\n"},
		{name: "body over 1 MB", contentType: "application/json", body: toJSON(t, tooLarge), wantStatus: http.StatusRequestEntityTooLarge, wantBody: "request body must not be larger than 1048576 bytes\n"},
		{name: "spaces after the object cross 1 MB", contentType: "application/json", body: spacesOverTheLimit, wantStatus: http.StatusRequestEntityTooLarge, wantBody: "request body must not be larger than 1048576 bytes\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/attachment/table", bytes.NewReader(tt.body))
			if tt.contentType != "" {
				request.Header.Set("Content-Type", tt.contentType)
			}
			recorder := httptest.NewRecorder()

			handler(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d, body: %.120q", recorder.Code, tt.wantStatus, recorder.Body.String())
			}
			if tt.wantStatus == http.StatusOK && !strings.HasPrefix(recorder.Body.String(), tt.wantBody) {
				t.Errorf("response body %.40q does not start with %q", recorder.Body.String(), tt.wantBody)
			}
			if tt.wantStatus != http.StatusOK && recorder.Body.String() != tt.wantBody {
				t.Errorf("response body = %q, want %q", recorder.Body.String(), tt.wantBody)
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
	handler, output := testHandler(t, newTestQueue(t, 1, 1), pdfType.NewTableAttachment)
	body := toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json"))
	request := httptest.NewRequest(http.MethodPost, "/attachment/table", bytes.NewReader(body))

	handler(&failingResponseWriter{header: http.Header{}}, request)

	want := "POST /attachment/table: write PDF response: "
	if !strings.Contains(output.String(), want) || !strings.Contains(output.String(), "broken pipe") {
		t.Errorf("log output does not contain %q with the write error: %s", want, output.String())
	}
}

// countingDocument is a table attachment that counts its generations.
type countingDocument struct {
	*pdfType.TableAttachment
	generations *atomic.Int32
}

func (d countingDocument) GeneratePDF() (*fpdf.Fpdf, error) {
	d.generations.Add(1)
	return d.TableAttachment.GeneratePDF()
}

// panickingDocument is a table attachment whose generation panics.
type panickingDocument struct{ *pdfType.TableAttachment }

func (panickingDocument) GeneratePDF() (*fpdf.Fpdf, error) { panic("layout index out of range") }

// unfinishedDocument is a table attachment whose PDF leaves a transformation open, which the PDF library refuses to serialize.
type unfinishedDocument struct{ *pdfType.TableAttachment }

func (d unfinishedDocument) GeneratePDF() (*fpdf.Fpdf, error) {
	pdf, err := d.TableAttachment.GeneratePDF()
	if err == nil {
		pdf.TransformBegin()
	}
	return pdf, err
}

// internalReadErrorDocument is a table attachment whose request reading fails with an internal error that has no client message.
type internalReadErrorDocument struct{ *pdfType.TableAttachment }

func (internalReadErrorDocument) SetDataFromRequest(*http.Request) error {
	return errors.New("open /srv/app/state.json: permission denied")
}

// lastFooterFailingDocument is a table attachment whose footer fails on the last page, which the PDF library prints only while serializing.
type lastFooterFailingDocument struct{ *pdfType.TableAttachment }

func (d lastFooterFailingDocument) GeneratePDF() (*fpdf.Fpdf, error) {
	pdf, err := d.TableAttachment.GeneratePDF()
	if err == nil {
		pdf.SetFooterFuncLpi(func(lastPage bool) {
			if lastPage {
				pdf.SetError(errors.New("footer text does not fit"))
			}
		})
	}
	return pdf, err
}

func TestForDocument_fullQueueIsAnsweredBusyAndTheRequestIsNotGenerated(t *testing.T) {
	queue := newTestQueue(t, 1, 1)
	release := blockWorkers(t, queue, 1)
	if !queue.tryAdd(func() {}) {
		t.Fatalf("the queue did not accept the job that fills it")
	}
	var generations atomic.Int32
	handler, output := testHandler(t, queue, func(logger *zerolog.Logger) countingDocument {
		return countingDocument{TableAttachment: pdfType.NewTableAttachment(logger), generations: &generations}
	})
	request := httptest.NewRequest(http.MethodPost, "/attachment/table", bytes.NewReader(toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json"))))
	recorder := httptest.NewRecorder()

	handler(recorder, request)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	if want := "server is busy, try again later"; strings.TrimSpace(recorder.Body.String()) != want {
		t.Errorf("body = %q, want %q", recorder.Body.String(), want)
	}
	if want := "POST /attachment/table: generation queue is full"; !strings.Contains(output.String(), want) {
		t.Errorf("log output does not contain %q: %s", want, output.String())
	}

	release()
	time.Sleep(50 * time.Millisecond) // a wrongly queued request would be generated now
	if got := generations.Load(); got != 0 {
		t.Errorf("rejected request was generated %d times", got)
	}

	assertPdf(t, post(t, handler, toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json"))))
}

func TestForDocument_requestWhoseClientLeftWhileWaitingIsNotGenerated(t *testing.T) {
	queue := newTestQueue(t, 1, 1)
	release := blockWorkers(t, queue, 1)
	var generations atomic.Int32
	handler, output := testHandler(t, queue, func(logger *zerolog.Logger) countingDocument {
		return countingDocument{TableAttachment: pdfType.NewTableAttachment(logger), generations: &generations}
	})
	ctx, cancel := context.WithCancel(context.Background())
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/attachment/table", bytes.NewReader(toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json"))))
	recorder := httptest.NewRecorder()

	answered := make(chan struct{})
	go func() {
		handler(recorder, request)
		close(answered)
	}()
	time.Sleep(50 * time.Millisecond) // the request is decoded and waits in the queue
	cancel()
	release()

	select {
	case <-answered:
	case <-time.After(waitTimeout):
		t.Fatalf("handler did not return after the client left")
	}
	if got := generations.Load(); got != 0 {
		t.Errorf("request of a client that left was generated %d times", got)
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("response body = %.40q, want nothing written for a client that left", recorder.Body.String())
	}
	if want := "POST /attachment/table: client left before the PDF was generated: context canceled"; !strings.Contains(output.String(), want) {
		t.Errorf("log output does not contain %q: %s", want, output.String())
	}
}

func TestForDocument_pdfThatCannotBeSerializedIsAnsweredWithAnError(t *testing.T) {
	handler, output := testHandler(t, newTestQueue(t, 1, 1), func(logger *zerolog.Logger) unfinishedDocument {
		return unfinishedDocument{pdfType.NewTableAttachment(logger)}
	})

	recorder := post(t, handler, toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json")))

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	if recorder.Body.String() != generationFailed {
		t.Errorf("response body = %q, want %q", recorder.Body.String(), generationFailed)
	}
	if want := "POST /: serialize PDF: transformation procedure must be explicitly ended"; !strings.Contains(output.String(), want) {
		t.Errorf("log output does not contain %q: %s", want, output.String())
	}
}

func TestForDocument_errorOfTheLastPageFooterIsAnsweredWithAnErrorInsteadOfAnEmptyPDF(t *testing.T) {
	handler, output := testHandler(t, newTestQueue(t, 1, 1), func(logger *zerolog.Logger) lastFooterFailingDocument {
		return lastFooterFailingDocument{pdfType.NewTableAttachment(logger)}
	})

	recorder := post(t, handler, toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json")))

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	if recorder.Body.String() != generationFailed {
		t.Errorf("response body = %q, want %q", recorder.Body.String(), generationFailed)
	}
	if want := "POST /: serialize PDF: footer text does not fit"; !strings.Contains(output.String(), want) {
		t.Errorf("log output does not contain %q: %s", want, output.String())
	}
}

func TestForDocument_panickingGenerationIsAnsweredWithAnErrorAndTheWorkerKeepsWorking(t *testing.T) {
	queue := newTestQueue(t, 1, 1)
	panicking, output := testHandler(t, queue, func(logger *zerolog.Logger) panickingDocument {
		return panickingDocument{pdfType.NewTableAttachment(logger)}
	})
	working, _ := testHandler(t, queue, pdfType.NewTableAttachment)
	body := toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json"))

	recorder := post(t, panicking, body)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	if recorder.Body.String() != generationFailed {
		t.Errorf("response body = %q, want %q", recorder.Body.String(), generationFailed)
	}
	if want := "POST /: generate PDF: panic: layout index out of range"; !strings.Contains(output.String(), want) {
		t.Errorf("log output does not contain %q: %s", want, output.String())
	}
	assertPdf(t, post(t, working, body))
}

func TestForDocument_otherMethodsAreAnsweredNotFoundWithoutReadingTheRequest(t *testing.T) {
	var generations atomic.Int32
	handler, output := testHandler(t, newTestQueue(t, 1, 1), func(logger *zerolog.Logger) countingDocument {
		return countingDocument{TableAttachment: pdfType.NewTableAttachment(logger), generations: &generations}
	})
	body := toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json"))

	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		recorder := httptest.NewRecorder()
		handler(recorder, httptest.NewRequest(method, "/attachment/table", bytes.NewReader(body)))

		if recorder.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want %d", method, recorder.Code, http.StatusNotFound)
		}
	}
	if got := generations.Load(); got != 0 {
		t.Errorf("requests with other methods were generated %d times", got)
	}
	if output.Len() != 0 {
		t.Errorf("requests with other methods were logged: %s", output.String())
	}
}
