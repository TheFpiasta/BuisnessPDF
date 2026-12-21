package main

import (
	"SimpleInvoice/config"
	"SimpleInvoice/pdfHandler"
	"SimpleInvoice/pdfType"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/rs/zerolog"
)

var logger zerolog.Logger

// setupServerMux routes the document endpoints to their PDF handlers, which generate on queue;
// every other path is answered 404.
func setupServerMux(queue *pdfHandler.GenerationQueue) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/invoice", pdfHandler.ForDocument(queue, &logger, pdfType.NewInvoice))
	mux.Handle("/delivery-node", pdfHandler.ForDocument(queue, &logger, pdfType.NewDeliveryNode))
	mux.Handle("/attachment/table", pdfHandler.ForDocument(queue, &logger, pdfType.NewTableAttachment))

	return mux
}

// setupServer returns the server for handler with the configured timeouts.
func setupServer(handler http.Handler) *http.Server {
	settings := config.Server

	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: settings.ReadHeaderTimeout,
		ReadTimeout:       settings.ReadTimeout,
		WriteTimeout:      settings.WriteTimeout,
		IdleTimeout:       settings.IdleTimeout,
	}
}

// startListening listens on address and logs the address the server really listens on.
func startListening(address string) (net.Listener, error) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", address, err)
	}

	logger.Debug().Msgf("start server on %s", listener.Addr())

	return listener, nil
}

func main() {
	err := initLogger(config.Logging.Level, config.Logging.Directory)
	if err != nil {
		log.Fatal(err.Error())
	}

	queue, err := pdfHandler.StartGenerationQueue(config.Queue.Workers, config.Queue.Size)
	if err != nil {
		log.Fatal(err.Error())
	}

	listener, err := startListening(config.Server.ListenAddress)
	if err != nil {
		log.Fatal(err.Error())
	}

	if config.Server.OpenBrowserOnStartup {
		go openBrowser(browserURL(listener.Addr()))
	}

	log.Fatal(setupServer(setupServerMux(queue)).Serve(listener))
}

// browserURL is the URL of the server listening on address, with localhost for an address on every interface.
func browserURL(address net.Addr) string {
	host, port, _ := net.SplitHostPort(address.String())
	if ip := net.ParseIP(host); ip == nil || ip.IsUnspecified() {
		host = "localhost"
	}

	return "http://" + net.JoinHostPort(host, port) + "/"
}

// openBrowser opens url in the default browser. A failure is logged; the server keeps running.
func openBrowser(url string) {
	var err error

	switch runtime.GOOS {
	case "linux":
		err = exec.Command("xdg-open", url).Start()
	case "windows":
		err = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		err = exec.Command("open", url).Start()
	default:
		err = fmt.Errorf("unsupported platform %s", runtime.GOOS)
	}
	if err != nil {
		logError(fmt.Errorf("open browser on %s: %w", url, err))
	}
}

// initLogger sets up the package logger. loggingLevel is a zerolog level number from -1 (trace) to 5 (panic),
// any other value logs from error on. An empty logDir logs to the console, otherwise into a new file in logDir.
func initLogger(loggingLevel int, logDir string) (err error) {
	logLevel := zerolog.ErrorLevel
	if loggingLevel >= int(zerolog.TraceLevel) && loggingLevel <= int(zerolog.PanicLevel) {
		logLevel = zerolog.Level(loggingLevel)
	}

	if logDir == "" {
		logger = zerolog.New(zerolog.ConsoleWriter{Out: os.Stdout}).Level(logLevel).With().Timestamp().Logger()
	} else {
		err = os.MkdirAll(logDir, os.ModePerm)
		if err != nil {
			return fmt.Errorf("init logger: %w", err)
		}

		now := time.Now()
		logName := filepath.Join(logDir, fmt.Sprintf("%s-%03d.log", now.Format("2006-01-02_15-04-05"), now.Nanosecond()/int(time.Millisecond)))
		var mainLogFile *os.File
		mainLogFile, err = os.OpenFile(logName, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0666)
		if err != nil {
			return fmt.Errorf("init logger: %w", err)
		}

		logger = zerolog.New(mainLogFile).Level(logLevel).With().Timestamp().Logger()
	}

	return nil
}

func logError(err error) {
	logger.Error().Msg(err.Error())
}
