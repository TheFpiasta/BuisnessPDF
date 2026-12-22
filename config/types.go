package config

import "time"

// server holds the settings of the HTTP server.
type server struct {
	// ListenAddress is the TCP address the server listens on, as host:port. An empty host listens on every interface.
	ListenAddress string
	// ReadHeaderTimeout is the time a client has to send the request headers.
	ReadHeaderTimeout time.Duration
	// ReadTimeout is the time a client has to send the whole request, body included.
	ReadTimeout time.Duration
	// WriteTimeout is the time the server has from the end of the request headers to the end of the response,
	// waiting in the generation queue included. A response that is not written in time is cut off.
	WriteTimeout time.Duration
	// IdleTimeout is the time a keep-alive connection stays open between two requests.
	IdleTimeout time.Duration
	// OpenBrowserOnStartup opens the server address in the default browser after the start.
	OpenBrowserOnStartup bool
}

// request holds the limits of a request.
type request struct {
	// MaxBodyBytes is the largest accepted request body in bytes; a larger body is answered 413.
	MaxBodyBytes int64
}

// queue holds the settings of the PDF generation queue.
type queue struct {
	// Workers is the number of PDFs generated at the same time. Must be at least 1.
	Workers int
	// Size is the number of requests that wait in arrival order for a free worker.
	// A request that finds the queue full is answered 503. Must not be negative.
	Size int
}

// pdf holds the settings of the PDF generation.
type pdf struct {
	// FontDirectory is the directory the OpenSans font files are loaded from, absolute or relative to the working directory.
	// The files are read once per process.
	FontDirectory string
	// ShowDebugFrames draws the DIN 5008 field frames on every page, to check the layout.
	ShowDebugFrames bool
	// RepeatTableHeader prints a table's header again at the top of every page its rows continue on;
	// a row that does not fit the rest of a page then moves whole to the next page. Off prints the header once.
	RepeatTableHeader bool
	// ContentTextSize is the font size in pt of a letter's content text (opening text, tables, closing text, signature block):
	// one of the DIN 5008 sizes 10, 11 or 12, each printed with its DIN 5008 line gap. Any other value fails every letter.
	ContentTextSize float64
}

// logo holds the allowed URLs and the limits of the logo download of a letter.
type logo struct {
	// AllowedURLPatterns are the regular expressions (Go syntax) of the logo URLs the service downloads. A logo URL, and every
	// URL a download is redirected to, has to match one of them as a whole, e.g. `https://cdn\.example\.com/logos/.*`.
	// A logo URL that matches none is answered 400; empty allows no logo, `.*` allows every URL, internal ones included.
	AllowedURLPatterns []string
	// DownloadTimeout is the time the logo host has to send the whole logo; a logo that takes longer is answered 504.
	DownloadTimeout time.Duration
	// MaxBytes is the largest logo in bytes; a larger logo is answered 422.
	MaxBytes int64
}

// logging holds the settings of the log.
type logging struct {
	// Level is the lowest level that is logged: -1 trace, 0 debug, 1 info, 2 warn, 3 error, 4 fatal, 5 panic.
	// Any other value logs from error on.
	Level int
	// Directory is the directory the log file is written to; it is created if missing. Empty logs to the console.
	Directory string
}
