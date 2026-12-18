package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/rs/zerolog"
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

func TestExampleRequestsReturnPdf(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		example string
	}{
		{name: "invoice", handler: invoiceRequest, example: "pdfType/pdfInvoiceExample.json"},
		{name: "delivery note", handler: deliveryNodeRequest, example: "pdfType/pdfDeliveryNoteExample.json"},
		{name: "table attachment", handler: attachmentTableRequest, example: "pdfType/tableAttachmentExample.json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := toJSON(t, readExample(t, tt.example))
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
