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

// generationFailedMessage is the whole answer to every server fault; the cause only goes to the log.
const generationFailedMessage = "the PDF could not be generated"

// writeError answers err: a RequestError with its status and client message, any other error as a server fault.
// Only a RequestError carries a text for the client.
func writeError(w http.ResponseWriter, err error) {
	var requestError *pdfType.RequestError
	if errors.As(err, &requestError) {
		http.Error(w, requestError.ClientMessage, requestError.Status)
		return
	}

	http.Error(w, generationFailedMessage, http.StatusInternalServerError)
}

// executeHandler reads the request into handler, generates the PDF on queue and writes it as the response.
// An error in the request, found while reading it or while generating the PDF, is answered as a RequestError.
func executeHandler(handler pdfType.PdfType, queue *GenerationQueue, logger *zerolog.Logger, w http.ResponseWriter, r *http.Request) {
	err := handler.SetDataFromRequest(r)
	if err != nil {
		logRequest(logger.Error(), r, "%v", err)
		writeError(w, err)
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
		logRequest(logger.Warn(), r, "generation queue is full, answered %d", http.StatusServiceUnavailable)
		http.Error(w, "server is busy, try again later", http.StatusServiceUnavailable)
		return
	}
	<-done

	if clientLeft != nil {
		logRequest(logger.Warn(), r, "client left before the PDF was generated: %v", clientLeft)
		return
	}
	if err != nil {
		logRequest(logger.Error(), r, "%v", err)
		writeError(w, err)
		return
	}

	err = pdf.Output(w)
	if err != nil {
		logRequest(logger.Error(), r, "write PDF response: %v", err)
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

// logRequest logs the message formatted from format and args on event, prefixed with the method and path of request r.
func logRequest(event *zerolog.Event, r *http.Request, format string, args ...any) {
	event.Msgf("%s %s: %s", r.Method, r.URL.Path, fmt.Sprintf(format, args...))
}
