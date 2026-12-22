package pdfType

import (
	"SimpleInvoice/config"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/rs/zerolog"
)

// RequestError is an error in the request a client sent, or in the logo its URL names. Status is the HTTP status code to answer it with,
// ClientMessage is the whole text the client gets. Err is the cause, if there is one; it only goes to the log.
type RequestError struct {
	Status        int
	ClientMessage string
	Err           error
}

func (e *RequestError) Error() string {
	if e.Err == nil {
		return e.ClientMessage
	}

	return e.ClientMessage + ": " + e.Err.Error()
}

func (e *RequestError) Unwrap() error {
	return e.Err
}

// newRequestError returns a RequestError with status, the client message formatted from format and args,
// and cause for the log, which is nil when there is none.
func newRequestError(status int, cause error, format string, args ...any) *RequestError {
	return &RequestError{Status: status, ClientMessage: fmt.Sprintf(format, args...), Err: cause}
}

// unknownFieldPrefix starts the message of encoding/json for a field the target does not have.
// encoding/json has no error type for this case, so the message is the only way to recognize it.
const unknownFieldPrefix = "json: unknown field "

// readRequest decodes the request body into data and validates it with validate. document names the document type in the errors.
// validate returns an error that states the broken rule for the client; it is answered 400 with that rule as the client message.
// After a validation error data is reset, so no invalid request data is kept. A failure to close the body is only logged.
func readRequest[T any](request *http.Request, logger *zerolog.Logger, document string, data *T, validate func() error) error {
	defer func() {
		if err := request.Body.Close(); err != nil {
			logger.Error().Msgf("close %s request body: %v", document, err)
		}
	}()

	if err := decodeJSONRequest(request, data); err != nil {
		return fmt.Errorf("read %s request: %w", document, err)
	}

	if err := validate(); err != nil {
		var empty T
		*data = empty
		return fmt.Errorf("validate %s request: %w", document, newRequestError(http.StatusBadRequest, nil, "%s", err))
	}

	return nil
}

// decodeJSONRequest decodes the request body, which must be exactly one JSON object, into target.
// A request with a Content-Type other than application/json, a body larger than the configured limit,
// fields target does not have, data after the JSON object or a body that cannot be read is rejected with a RequestError.
func decodeJSONRequest(request *http.Request, target any) error {
	if contentType := request.Header.Get("Content-Type"); contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || mediaType != "application/json" {
			return newRequestError(http.StatusUnsupportedMediaType, err, "Content-Type must be application/json, got %q", contentType)
		}
	}

	decoder := json.NewDecoder(http.MaxBytesReader(nil, request.Body, config.Request.MaxBodyBytes))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return decodeError(err)
	}

	// what follows the object is decoded as one more JSON value of any kind: a value or broken JSON is data after the object,
	// any other error comes from reading the body
	var syntaxError *json.SyntaxError
	err := decoder.Decode(&json.RawMessage{})

	switch {
	case errors.Is(err, io.EOF):
		return nil
	case err == nil, errors.As(err, &syntaxError), errors.Is(err, io.ErrUnexpectedEOF):
		return newRequestError(http.StatusBadRequest, err, "request body must only contain a single JSON object")
	default:
		return decodeError(err)
	}
}

// decodeError turns an error of the JSON decoder into a RequestError that says what is wrong with the request body.
// Any other error is a failed read of the body, for example a client that is gone or a read timeout.
// The client message never contains the error text of the library; it is the cause, which only goes to the log.
func decodeError(err error) error {
	var syntaxError *json.SyntaxError
	var unmarshalTypeError *json.UnmarshalTypeError
	var maxBytesError *http.MaxBytesError

	switch {
	case errors.As(err, &syntaxError):
		return newRequestError(http.StatusBadRequest, err, "request body contains badly-formed JSON at position %d", syntaxError.Offset)
	case errors.Is(err, io.ErrUnexpectedEOF):
		return newRequestError(http.StatusBadRequest, err, "request body contains badly-formed JSON")
	case errors.As(err, &unmarshalTypeError):
		return newRequestError(http.StatusBadRequest, err, "request body contains an invalid value for the %q field at position %d", unmarshalTypeError.Field, unmarshalTypeError.Offset)
	case strings.HasPrefix(err.Error(), unknownFieldPrefix):
		return newRequestError(http.StatusBadRequest, err, "request body contains unknown field %s", strings.TrimPrefix(err.Error(), unknownFieldPrefix))
	case errors.Is(err, io.EOF):
		return newRequestError(http.StatusBadRequest, nil, "request body must not be empty")
	case errors.As(err, &maxBytesError):
		return newRequestError(http.StatusRequestEntityTooLarge, err, "request body must not be larger than %d bytes", maxBytesError.Limit)
	default:
		return newRequestError(http.StatusBadRequest, err, "request body could not be read")
	}
}
