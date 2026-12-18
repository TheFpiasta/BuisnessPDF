package pdfType

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

// maxRequestBodyBytes is the largest accepted request body: 1 MB.
const maxRequestBodyBytes = 1 << 20

// RequestError is an error in the request a client sent. Status is the HTTP status code to answer it with.
type RequestError struct {
	Status int
	Err    error
}

func (e *RequestError) Error() string {
	return e.Err.Error()
}

func (e *RequestError) Unwrap() error {
	return e.Err
}

// decodeJSONRequest decodes the request body, which must be exactly one JSON object, into target.
// A request with a Content-Type other than application/json, a body larger than maxRequestBodyBytes,
// fields target does not have or data after the JSON object is rejected with a RequestError.
func decodeJSONRequest(request *http.Request, target any) error {
	if contentType := request.Header.Get("Content-Type"); contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || mediaType != "application/json" {
			return &RequestError{Status: http.StatusUnsupportedMediaType, Err: fmt.Errorf("Content-Type must be application/json, got %q", contentType)}
		}
	}

	decoder := json.NewDecoder(http.MaxBytesReader(nil, request.Body, maxRequestBodyBytes))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return decodeError(err)
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return &RequestError{Status: http.StatusBadRequest, Err: errors.New("request body must only contain a single JSON object")}
	}

	return nil
}

// decodeError turns an error of the JSON decoder into a RequestError that says what is wrong with the request body.
func decodeError(err error) error {
	var syntaxError *json.SyntaxError
	var unmarshalTypeError *json.UnmarshalTypeError
	var maxBytesError *http.MaxBytesError

	switch {
	case errors.As(err, &syntaxError):
		return &RequestError{Status: http.StatusBadRequest, Err: fmt.Errorf("request body contains badly-formed JSON at position %d: %w", syntaxError.Offset, err)}
	case errors.Is(err, io.ErrUnexpectedEOF):
		return &RequestError{Status: http.StatusBadRequest, Err: fmt.Errorf("request body contains badly-formed JSON: %w", err)}
	case errors.As(err, &unmarshalTypeError):
		return &RequestError{Status: http.StatusBadRequest, Err: fmt.Errorf("request body contains an invalid value for the %q field at position %d: %w", unmarshalTypeError.Field, unmarshalTypeError.Offset, err)}
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return &RequestError{Status: http.StatusBadRequest, Err: fmt.Errorf("request body contains unknown field %s", strings.TrimPrefix(err.Error(), "json: unknown field "))}
	case errors.Is(err, io.EOF):
		return &RequestError{Status: http.StatusBadRequest, Err: errors.New("request body must not be empty")}
	case errors.As(err, &maxBytesError):
		return &RequestError{Status: http.StatusRequestEntityTooLarge, Err: fmt.Errorf("request body must not be larger than %d bytes: %w", maxBytesError.Limit, err)}
	default:
		return &RequestError{Status: http.StatusInternalServerError, Err: fmt.Errorf("read request body: %w", err)}
	}
}
