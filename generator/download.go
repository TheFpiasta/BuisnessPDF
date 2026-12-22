package generator

import (
	"SimpleInvoice/config"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"regexp"
)

// imageTypes maps the media types of the images RegisterMimeImageToPdf accepts to the image types of the PDF library.
// Not the PDF library's ImageTypeFromMime: it sets its own error, which would hide the ImageError naming the image.
var imageTypes = map[string]string{"image/png": "png", "image/jpg": "jpg", "image/jpeg": "jpg"}

// maxRedirects is the number of redirects a download follows, the default of the HTTP client.
const maxRedirects = 10

// downloadImage downloads the image at imageURL within the configured download timeout and returns its image type and data.
// imageURL and every URL the download is redirected to have to match an allowed URL pattern (see checkAllowedURL).
// Every failure of the image is an *ImageError: a URL that matches no pattern is not allowed and not requested; an unreachable host,
// a status other than 2xx, a redirect to a URL that matches no pattern or a broken off download is not loaded; a host slower than
// the timeout timed out; and a Content-Type that is no JPEG or PNG or an image larger than the configured maximum is not supported.
// An invalid pattern is an error of the configuration, no *ImageError.
func downloadImage(imageURL string) (imageType string, data []byte, err error) {
	if err := checkAllowedURL(imageURL); err != nil {
		return "", nil, err
	}

	client := http.Client{
		Timeout: config.Logo.DownloadTimeout,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			return checkAllowedURL(request.URL.String())
		},
	}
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
		return "", nil, &ImageError{URL: imageURL, Reason: ImageNotSupported, Err: fmt.Errorf("Content-Type %q is neither image/jpeg nor image/png", contentType)}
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

// checkAllowedURL returns nil when imageURL as a whole matches one of the patterns of config.Logo.AllowedURLPatterns,
// an *ImageError (not allowed) when it matches none, and an error naming the pattern when a pattern is no valid regular expression,
// whichever pattern matches.
func checkAllowedURL(imageURL string) error {
	patterns := make([]*regexp.Regexp, 0, len(config.Logo.AllowedURLPatterns))
	for i, pattern := range config.Logo.AllowedURLPatterns {
		// the pattern has to match the whole URL, not a part of it
		compiled, err := regexp.Compile(`^(?:` + pattern + `)$`)
		if err != nil {
			return fmt.Errorf("config.Logo.AllowedURLPatterns[%d] %q: %w", i, pattern, err)
		}
		patterns = append(patterns, compiled)
	}

	for _, pattern := range patterns {
		if pattern.MatchString(imageURL) {
			return nil
		}
	}

	return &ImageError{URL: imageURL, Reason: ImageNotAllowed, Err: errors.New("it matches none of config.Logo.AllowedURLPatterns")}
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
