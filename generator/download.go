package generator

import (
	"SimpleInvoice/config"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
)

// imageTypes maps the media types of the images RegisterMimeImageToPdf accepts to the image types of the PDF library.
// Not the PDF library's ImageTypeFromMime: it sets its own error, which would hide the ImageError naming the image.
var imageTypes = map[string]string{"image/png": "png", "image/jpg": "jpg", "image/jpeg": "jpg", "image/gif": "gif"}

// downloadImage downloads the image at imageURL within the configured download timeout and returns its image type and data.
// Every failure is an *ImageError: an unreachable host, a status other than 2xx or a broken off download is not loaded,
// a host slower than the timeout timed out, and a Content-Type that is no JPEG, PNG or GIF or an image larger than the
// configured maximum is not supported.
func downloadImage(imageURL string) (imageType string, data []byte, err error) {
	client := http.Client{Timeout: config.Logo.DownloadTimeout}
	response, err := client.Get(imageURL)
	if err != nil {
		return "", nil, loadError(imageURL, err)
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode > 299 {
		return "", nil, &ImageError{URL: imageURL, Reason: ImageNotLoaded, Err: fmt.Errorf("host answered %q", response.Status)}
	}

	contentType := response.Header.Get("Content-Type")
	mediaType, _, _ := mime.ParseMediaType(contentType)
	imageType = imageTypes[mediaType]
	if imageType == "" {
		return "", nil, &ImageError{URL: imageURL, Reason: ImageNotSupported, Err: fmt.Errorf("Content-Type %q is none of image/jpeg, image/png and image/gif", contentType)}
	}

	maxBytes := config.Logo.MaxBytes
	data, err = io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return "", nil, loadError(imageURL, err)
	}
	if int64(len(data)) > maxBytes {
		return "", nil, &ImageError{URL: imageURL, Reason: ImageNotSupported, Err: fmt.Errorf("image is larger than %d bytes", maxBytes)}
	}

	return imageType, data, nil
}

// loadError returns the *ImageError for err, an error of downloading the image at imageURL: timed out when the host was slower
// than the download timeout, else not loaded.
func loadError(imageURL string, err error) *ImageError {
	reason := ImageNotLoaded
	var netError net.Error
	if errors.As(err, &netError) && netError.Timeout() {
		reason = ImageTimedOut
	}

	return &ImageError{URL: imageURL, Reason: reason, Err: err}
}
