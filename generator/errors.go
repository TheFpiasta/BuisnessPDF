package generator

import "fmt"

// ImageErrorReason says why an image could not be registered.
type ImageErrorReason int

const (
	// ImageNotLoaded is an image whose host could not be reached, answered with a status other than 2xx or broke off the download.
	ImageNotLoaded ImageErrorReason = iota
	// ImageTimedOut is an image whose host did not send it within the configured download time.
	ImageTimedOut
	// ImageNotSupported is a download that is no usable image: no JPEG or PNG Content-Type, data the PDF library
	// cannot read, or more bytes than the configured maximum.
	ImageNotSupported
	// ImageNotAllowed is an image whose URL matches none of the configured allowed URL patterns; it is not downloaded.
	ImageNotAllowed
)

// ImageError is an image at URL that RegisterMimeImageToPdf could not register, for Reason. Err is the cause.
type ImageError struct {
	URL    string
	Reason ImageErrorReason
	Err    error
}

func (e *ImageError) Error() string {
	switch e.Reason {
	case ImageTimedOut:
		return fmt.Sprintf("image %s timed out: %v", e.URL, e.Err)
	case ImageNotSupported:
		return fmt.Sprintf("image %s is not a supported image: %v", e.URL, e.Err)
	case ImageNotAllowed:
		return fmt.Sprintf("image %s is not allowed: %v", e.URL, e.Err)
	default:
		return fmt.Sprintf("image %s could not be loaded: %v", e.URL, e.Err)
	}
}

func (e *ImageError) Unwrap() error {
	return e.Err
}
