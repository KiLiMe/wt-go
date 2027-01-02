package desktop

import (
	"errors"
	"log"
	"net"
	"net/http"
	// Registered for its handlers: the profiles are the standard library's,
	// and no listener exists unless VIVATERM_PPROF names one.
	_ "net/http/pprof"
	"os"
	"sync"
)

// profileEnv is the opt-in environment variable for the local pprof server.
// ADR-110's clean rename gives it the VIVATERM_ prefix; the legacy WTGO_PPROF
// name is not read.
const profileEnv = "VIVATERM_PPROF"

// startProfileServer listens on addr and serves net/http/pprof on the default
// mux. It returns the bound address (for addr with port 0) and a stop function
// that closes the listener and server; an empty addr starts nothing. It is a
// local debugging door: callers own the address and should normally pass a
// loopback address such as 127.0.0.1:6060.
func startProfileServer(addr string) (bound string, stop func(), err error) {
	if addr == "" {
		return "", func() {}, nil
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return "", func() {}, err
	}
	bound = listener.Addr().String()
	server := &http.Server{Handler: http.DefaultServeMux}
	var once sync.Once
	stop = func() {
		once.Do(func() {
			_ = server.Close()
			_ = listener.Close()
		})
	}
	go func() {
		// The window goes on without the profile server: a profile is not worth
		// a window that does not open. A port already taken is answered here.
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("vivaterm: the profile server on %s: %v", bound, err)
		}
	}()
	return bound, stop, nil
}

// startProfileServerFromEnv is the testable boundary: getenv supplies the
// environment and start starts a server (normally startProfileServer). An
// empty VIVATERM_PPROF starts nothing; failures are logged with the existing
// vivaterm.log prefix and never block the window.
func startProfileServerFromEnv(getenv func(string) string, start func(string) (string, func(), error)) func() {
	addr := getenv(profileEnv)
	if addr == "" {
		return func() {}
	}
	_, stop, err := start(addr)
	if err != nil {
		log.Printf("vivaterm: the profile server on %s: %v", addr, err)
		return func() {}
	}
	if stop == nil {
		return func() {}
	}
	return stop
}

// startProfileFromEnv starts the local pprof server only when VIVATERM_PPROF is
// non-empty. Only desktop.Run's window path calls it; CLI diag/mcp/version
// return before logging and never open a listener.
func startProfileFromEnv() func() {
	return startProfileServerFromEnv(os.Getenv, startProfileServer)
}
