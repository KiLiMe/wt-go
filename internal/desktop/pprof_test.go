package desktop

import (
	"bytes"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestProfileServerServesPprofAndStops(t *testing.T) {
	addr, stop, err := startProfileServer("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if !strings.HasPrefix(addr, "127.0.0.1:") || strings.HasSuffix(addr, ":0") {
		t.Fatalf("bound address = %q, want an ephemeral loopback address", addr)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + addr + "/debug/pprof/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "goroutine") {
		t.Fatalf("pprof index = %d %q, want 200 with profile list", resp.StatusCode, body)
	}
	stop()
	stop() // idempotent
	deadline := time.Now().Add(2 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err != nil {
			break
		}
		_ = conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("profile listener is still accepting connections after stop")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestProfileServerEmptyAndInvalidAddress(t *testing.T) {
	addr, stop, err := startProfileServer("")
	if addr != "" || err != nil {
		t.Fatalf("empty address = %q, %v; want no listener and no error", addr, err)
	}
	stop()
	stop()

	_, stop, err = startProfileServer("127.0.0.1:not-a-port")
	if err == nil {
		t.Fatal("invalid address started a profile listener")
	}
	stop()
	stop()
}

func TestProfileServerFromEnvInjection(t *testing.T) {
	// Empty or unset environment starts nothing.
	calls := 0
	noop := startProfileServerFromEnv(func(string) string { return "" }, func(string) (string, func(), error) {
		calls++
		return "", func() {}, nil
	})
	if calls != 0 {
		t.Fatalf("empty VIVATERM_PPROF called start %d times", calls)
	}
	noop()

	// A non-empty value passes the exact address to the listener helper.
	var gotAddr string
	stopped := false
	stop := startProfileServerFromEnv(func(key string) string {
		if key != "VIVATERM_PPROF" {
			t.Errorf("env key = %q, want VIVATERM_PPROF", key)
		}
		return "127.0.0.1:6060"
	}, func(addr string) (string, func(), error) {
		gotAddr = addr
		return addr, func() { stopped = true }, nil
	})
	if gotAddr != "127.0.0.1:6060" {
		t.Fatalf("start address = %q", gotAddr)
	}
	stop()
	if !stopped {
		t.Fatal("returned stop was not wired to the server stop")
	}
}

func TestProfileServerErrorLoggedAndDoesNotPanic(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	stop := startProfileServerFromEnv(func(string) string { return "127.0.0.1:not-a-port" }, startProfileServer)
	stop()
	stop()
	out := buf.String()
	if !strings.Contains(out, "vivaterm: the profile server on 127.0.0.1:not-a-port:") {
		t.Fatalf("listen failure log = %q, want vivaterm prefix and address", out)
	}
}

func runDesktopHandled(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	oldArgs := os.Args
	oldIn, oldOut, oldErr := os.Stdin, os.Stdout, os.Stderr
	defer func() {
		os.Args, os.Stdin, os.Stdout, os.Stderr = oldArgs, oldIn, oldOut, oldErr
	}()
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_ = inW.Close()
	os.Args = append([]string{"vivaterm"}, args...)
	os.Stdin, os.Stdout, os.Stderr = inR, outW, errW
	code = Run()
	_ = outW.Close()
	_ = errW.Close()
	_ = inR.Close()
	outBytes, _ := io.ReadAll(outR)
	errBytes, _ := io.ReadAll(errR)
	_ = outR.Close()
	_ = errR.Close()
	return code, string(outBytes), string(errBytes)
}

func TestCLICommandsDoNotStartProfileServer(t *testing.T) {
	t.Setenv("VIVATERM_PPROF", "127.0.0.1:not-a-port")
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	for _, args := range [][]string{{"version"}, {"diag", "--json"}, {"mcp"}} {
		code, _, _ := runDesktopHandled(t, args...)
		if code != 0 {
			t.Fatalf("vivaterm %v exit = %d, want 0", args, code)
		}
		if strings.Contains(buf.String(), "profile server") {
			t.Fatalf("vivaterm %v started the profile server: %q", args, buf.String())
		}
	}
}

func TestProfileFromEnvUsesOnlyNewName(t *testing.T) {
	t.Setenv("WTGO_PPROF", "127.0.0.1:not-a-port")
	t.Setenv("VIVATERM_PPROF", "")
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	stop := startProfileFromEnv()
	stop()
	if buf.Len() != 0 {
		t.Fatalf("legacy WTGO_PPROF or empty VIVATERM_PPROF opened a listener: %q", buf.String())
	}
}
