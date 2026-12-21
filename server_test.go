package main

import (
	"SimpleInvoice/config"
	"SimpleInvoice/pdfHandler"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"
)

// waitTimeout bounds every wait for the server; a correct server reaches each state within milliseconds.
const waitTimeout = 5 * time.Second

// startTestQueue starts a generation queue for the test or fails it.
func startTestQueue(t *testing.T) *pdfHandler.GenerationQueue {
	t.Helper()

	queue, err := pdfHandler.StartGenerationQueue(1, 10)
	if err != nil {
		t.Fatalf("start generation queue: %v", err)
	}

	return queue
}

// serveThroughMux answers one request with the routes of the service.
func serveThroughMux(t *testing.T, method string, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	recorder := httptest.NewRecorder()
	setupServerMux(startTestQueue(t)).ServeHTTP(recorder, request)

	return recorder
}

func TestSetupServerMux_eachRouteGeneratesItsOwnDocumentType(t *testing.T) {
	logoURL := localLogoURL(t)
	invoice := toJSON(t, withLogo(readExample(t, "pdfType/pdfInvoiceExample.json"), logoURL))
	deliveryNote := toJSON(t, withLogo(readExample(t, "pdfType/pdfDeliveryNoteExample.json"), logoURL))
	table := toJSON(t, readExample(t, "pdfType/tableAttachmentExample.json"))

	routes := []struct {
		path      string
		own       []byte
		otherType []byte // the example of another document type, which this route must reject
	}{
		{path: "/invoice", own: invoice, otherType: table},
		{path: "/delivery-node", own: deliveryNote, otherType: table},
		{path: "/attachment/table", own: table, otherType: invoice},
	}

	for _, route := range routes {
		t.Run(route.path, func(t *testing.T) {
			assertPdf(t, serveThroughMux(t, http.MethodPost, route.path, route.own))
			assertBadRequest(t, serveThroughMux(t, http.MethodPost, route.path, route.otherType))
		})
	}
}

func TestSetupServerMux_otherMethodsOnARouteAreAnsweredLikeAnUnknownPath(t *testing.T) {
	methods := []string{http.MethodGet, http.MethodHead, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions, "PROPFIND"}

	for _, path := range []string{"/invoice", "/delivery-node", "/attachment/table"} {
		for _, method := range methods {
			t.Run(method+" "+path, func(t *testing.T) {
				unknownPath := serveThroughMux(t, method, "/no-such-route", nil)

				got := serveThroughMux(t, method, path, nil)

				if got.Code != http.StatusNotFound {
					t.Errorf("status = %d, want %d", got.Code, http.StatusNotFound)
				}
				if got.Body.String() != unknownPath.Body.String() {
					t.Errorf("body = %q, want the body of an unknown path %q", got.Body.String(), unknownPath.Body.String())
				}
				if allow := got.Header().Get("Allow"); allow != "" {
					t.Errorf("Allow header = %q, want none", allow)
				}
				for name := range unknownPath.Header() {
					if got.Header().Get(name) != unknownPath.Header().Get(name) {
						t.Errorf("header %s = %q, want %q as for an unknown path", name, got.Header().Get(name), unknownPath.Header().Get(name))
					}
				}
			})
		}
	}
}

func TestSetupServerMux_everyMethodOnAnUnknownPathIsAnsweredNotFound(t *testing.T) {
	for _, path := range []string{"/", "/no-such-route", "/invoice/extra", "/attachment"} {
		for _, method := range []string{http.MethodPost, http.MethodGet} {
			if got := serveThroughMux(t, method, path, nil); got.Code != http.StatusNotFound {
				t.Errorf("%s %s status = %d, want %d", method, path, got.Code, http.StatusNotFound)
			}
		}
	}
}

func TestSetupServer_takesItsTimeoutsFromConfig(t *testing.T) {
	setDuration(t, &config.Server.ReadHeaderTimeout, 11*time.Second)
	setDuration(t, &config.Server.ReadTimeout, 31*time.Second)
	setDuration(t, &config.Server.WriteTimeout, 61*time.Second)
	setDuration(t, &config.Server.IdleTimeout, 121*time.Second)
	handler := http.NotFoundHandler()

	server := setupServer(handler)

	got := []time.Duration{server.ReadHeaderTimeout, server.ReadTimeout, server.WriteTimeout, server.IdleTimeout}
	want := []time.Duration{11 * time.Second, 31 * time.Second, 61 * time.Second, 121 * time.Second}
	for i, name := range []string{"ReadHeaderTimeout", "ReadTimeout", "WriteTimeout", "IdleTimeout"} {
		if got[i] != want[i] {
			t.Errorf("%s = %v, want %v", name, got[i], want[i])
		}
	}
	if server.Handler == nil {
		t.Errorf("server has no handler")
	}
}

func TestSetupServer_closesAConnectionThatDoesNotFinishItsHeaders(t *testing.T) {
	setDuration(t, &config.Server.ReadHeaderTimeout, 200*time.Millisecond)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	server := setupServer(setupServerMux(startTestQueue(t)))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	connection, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer connection.Close()
	if _, err := io.WriteString(connection, "POST /invoice HTTP/1.1\r\nHost: test\r\n"); err != nil {
		t.Fatalf("write partial headers: %v", err)
	}
	_ = connection.SetReadDeadline(time.Now().Add(waitTimeout))

	start := time.Now()
	_, err = io.ReadAll(connection)

	if err != nil {
		t.Fatalf("connection was not closed by the server: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("server closed the connection after %v, want about the ReadHeaderTimeout of 200ms", elapsed)
	}
}

// setDuration sets a duration setting for the duration of the test.
func setDuration(t *testing.T, setting *time.Duration, value time.Duration) {
	t.Helper()

	previous := *setting
	*setting = value
	t.Cleanup(func() { *setting = previous })
}

func TestStartListening_logsTheAddressTheServerReallyListensOn(t *testing.T) {
	output := captureLog(t)

	listener, err := startListening("127.0.0.1:0")
	if err != nil {
		t.Fatalf("startListening() error = %v", err)
	}
	defer listener.Close()

	_, port, _ := net.SplitHostPort(listener.Addr().String())
	if port == "0" || port == "" {
		t.Fatalf("listener has no real port: %s", listener.Addr())
	}
	if want := "start server on 127.0.0.1:" + port; !strings.Contains(output.String(), want) {
		t.Errorf("log output does not contain %q: %s", want, output.String())
	}
}

func TestStartListening_addressInUseIsAnErrorNamingTheAddress(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer occupied.Close()
	address := occupied.Addr().String()

	listener, err := startListening(address)

	if listener != nil {
		listener.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "listen on "+address) {
		t.Errorf("error = %v, want one naming %q", err, "listen on "+address)
	}
}

func TestBrowserURL_pointsToTheListeningAddress(t *testing.T) {
	tests := []struct {
		address string
		want    string
	}{
		{address: "[::]:10000", want: "http://localhost:10000/"},
		{address: "0.0.0.0:10000", want: "http://localhost:10000/"},
		{address: "127.0.0.1:8080", want: "http://127.0.0.1:8080/"},
		{address: "[::1]:9000", want: "http://[::1]:9000/"},
		{address: "192.168.1.20:443", want: "http://192.168.1.20:443/"},
	}

	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			address, err := net.ResolveTCPAddr("tcp", tt.address)
			if err != nil {
				t.Fatalf("resolve %s: %v", tt.address, err)
			}

			if got := browserURL(address); got != tt.want {
				t.Errorf("browserURL(%s) = %q, want %q", tt.address, got, tt.want)
			}
		})
	}
}

func TestOpenBrowser_failedLauncherIsLoggedAndTheProcessKeepsRunning(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skipf("the launcher of %s is not looked up in PATH", runtime.GOOS)
	}
	t.Setenv("PATH", t.TempDir()) // no launcher can be found, and no browser opens
	output := captureLog(t)
	const url = "http://localhost:10000/"

	openBrowser(url) // a process exit here ends the whole test run

	if want := "open browser on " + url + ": "; !strings.Contains(output.String(), want) || !strings.Contains(output.String(), "executable file not found") {
		t.Errorf("log output does not contain %q with the launcher error: %s", want, output.String())
	}
}
