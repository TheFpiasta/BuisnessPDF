package pdfType

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/rs/zerolog"
	"strings"
	"testing"
)

func TestLogError_logsMessageVerbatim(t *testing.T) {
	const message = "sum is 100% wrong, %d %s %v"

	types := []struct {
		name string
		new  func(logger *zerolog.Logger) PdfType
	}{
		{name: "invoice", new: func(logger *zerolog.Logger) PdfType { return NewInvoice(logger) }},
		{name: "delivery note", new: func(logger *zerolog.Logger) PdfType { return NewDeliveryNode(logger) }},
		{name: "table attachment", new: func(logger *zerolog.Logger) PdfType { return NewTableAttachment(logger) }},
	}
	errs := []struct {
		name string
		err  error
		want string
	}{
		{name: "plain error", err: errors.New(message), want: message},
		{name: "wrapped error", err: fmt.Errorf("outer step: %w", errors.New(message)), want: "outer step: " + message},
	}

	for _, pdfType := range types {
		for _, e := range errs {
			t.Run(pdfType.name+" "+e.name, func(t *testing.T) {
				var output bytes.Buffer
				logger := zerolog.New(&output).Level(zerolog.DebugLevel)

				pdfType.new(&logger).LogError(e.err)

				if !strings.Contains(output.String(), e.want) {
					t.Errorf("log output does not contain %q verbatim: %s", e.want, output.String())
				}
			})
		}
	}
}
