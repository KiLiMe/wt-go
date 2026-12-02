package app

import (
	"log"
	"net/http"
	"os"

	// Registered for its side of it: the profiles the address below serves are
	// the stdlib's own.
	_ "net/http/pprof"
)

// Boundary: the profile server a slow window is looked at through -- the door a
// bug report cannot open by itself, and that no release leaves open.

// serveProfile answers on the address WTGO_PPROF names, and on nothing at all
// when the environment does not name one: a window that is slow is measured by
// the person who sees it, with `go tool pprof http://localhost:6060/debug/pprof`
// rather than by a rebuilt binary with a profile in it.
//
// /debug/pprof is served by the stdlib, which reports the goroutines, the heap
// and the CPU of this process. It is a debugging door, so it is left closed
// unless the environment opens it by name.
func serveProfile() {
	addr := os.Getenv("WTGO_PPROF")
	if addr == "" {
		return
	}
	go func() {
		// The window goes on without it: a profile is not worth a window that
		// does not open, and a port already taken is the answer this gets.
		if err := http.ListenAndServe(addr, nil); err != nil {
			log.Printf("wt-go: the profile server on %s: %v", addr, err)
		}
	}()
}
