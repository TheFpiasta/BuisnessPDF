package pdfHandler

import (
	"SimpleInvoice/pdfType"
	"errors"
	"fmt"
	"net/http"

	"codeberg.org/go-pdf/fpdf"
	"github.com/rs/zerolog"
)

// ForDocument returns the handler that answers a POST request with the PDF of the document newDocument creates,
// generated on queue. Every other method is answered like an unknown path, so a caller cannot probe which routes exist.
// logger points to the logger to use; it is read on every request.
func ForDocument[T pdfType.PdfType](queue *GenerationQueue, logger *zerolog.Logger, newDocument func(logger *zerolog.Logger) T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}

		executeHandler(newDocument(logger), queue, logger, w, r)
	}
}

// executeHandler reads the request into handler, generates the PDF on queue and writes it as the response.
func executeHandler(handler pdfType.PdfType, queue *GenerationQueue, logger *zerolog.Logger, w http.ResponseWriter, r *http.Request) {
	err := handler.SetDataFromRequest(r)
	if err != nil {
		logError(logger, fmt.Errorf("%s %s: %w", r.Method, r.URL.Path, err))

		status := http.StatusBadRequest
		var requestError *pdfType.RequestError
		if errors.As(err, &requestError) {
			status = requestError.Status
		}
		http.Error(w, err.Error(), status)
		return
	}

	var pdf *fpdf.Fpdf
	var clientLeft error
	done := make(chan struct{})
	job := func() {
		defer close(done)
		defer func() {
			if recovered := recover(); recovered != nil {
				err = fmt.Errorf("generate PDF: panic: %v", recovered)
			}
		}()

		if clientLeft = r.Context().Err(); clientLeft != nil {
			return
		}
		pdf, err = generatePDF(handler)
	}

	if !queue.tryAdd(job) {
		logger.Warn().Msgf("%s %s: generation queue is full, answered %d", r.Method, r.URL.Path, http.StatusServiceUnavailable)
		http.Error(w, "server is busy, try again later", http.StatusServiceUnavailable)
		return
	}
	<-done

	if clientLeft != nil {
		logger.Warn().Msgf("%s %s: client left before the PDF was generated: %v", r.Method, r.URL.Path, clientLeft)
		return
	}
	if err != nil {
		logError(logger, fmt.Errorf("%s %s: %w", r.Method, r.URL.Path, err))
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	err = pdf.Output(w)
	if err != nil {
		logError(logger, fmt.Errorf("%s %s: write PDF response: %w", r.Method, r.URL.Path, err))
	}
}

// generatePDF generates the PDF of handler and serializes it, so that writing it to the client is the only step left.
func generatePDF(handler pdfType.PdfType) (*fpdf.Fpdf, error) {
	pdf, err := handler.GeneratePDF()
	if err != nil {
		return nil, err
	}

	pdf.Close()
	if err := pdf.Error(); err != nil {
		return nil, fmt.Errorf("serialize PDF: %w", err)
	}

	return pdf, nil
}

func logError(logger *zerolog.Logger, err error) {
	logger.Error().Msg(err.Error())
}
