package desktop

import (
	"errors"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivaui/viva/diagnostics"
)

func TestFormatVivaDiagnostic(t *testing.T) {
	event := diagnostics.Event{
		Level:     diagnostics.Warn,
		Subsystem: "window",
		Code:      "xcb-fallback",
		Message:   "using XCB\nbecause Wayland is unavailable",
		Attrs: []diagnostics.Attr{
			diagnostics.String("reason", "connect failed \"socket\""),
			diagnostics.Int("attempts", 3),
			diagnostics.Float("milliseconds", 12.5),
			diagnostics.Bool("fallback", true),
		},
	}
	want := "vivaterm: viva warn window/xcb-fallback: using XCB because Wayland is unavailable reason=\"connect failed \\\"socket\\\"\" attempts=3 milliseconds=12.5 fallback=true"
	if got := formatVivaDiagnostic(event); got != want {
		t.Errorf("formatVivaDiagnostic() = %q, want %q", got, want)
	}
	for level, wantLevel := range map[diagnostics.Level]string{
		diagnostics.Debug: "debug", diagnostics.Info: "info", diagnostics.Warn: "warn", diagnostics.Error: "error",
	} {
		line := formatVivaDiagnostic(diagnostics.Event{Level: level, Subsystem: "render", Code: "cpu-fallback", Message: "cpu"})
		if prefix := "vivaterm: viva " + wantLevel + " render/cpu-fallback: cpu"; line != prefix {
			t.Errorf("level %v line = %q, want %q", level, line, prefix)
		}
	}
	noCode := formatVivaDiagnostic(diagnostics.Event{Level: diagnostics.Info, Subsystem: "app", Message: "hello"})
	if noCode != "vivaterm: viva info app: hello" {
		t.Errorf("no-code line = %q", noCode)
	}
	// Untrusted-looking fields are single-lined and unsafe keys quoted.
	dirty := formatVivaDiagnostic(diagnostics.Event{
		Level: diagnostics.Warn, Subsystem: "ren\nder", Code: "x\ncb", Message: "line1\r\nline2",
		Attrs: []diagnostics.Attr{diagnostics.String("bad key\n", "value\nnext")},
	})
	if strings.ContainsAny(dirty, "\r\n") {
		t.Errorf("dirty event kept a newline: %q", dirty)
	}
	if !strings.Contains(dirty, "\"bad key \"=\"value\\nnext\"") {
		t.Errorf("dirty key/value not quoted safely: %q", dirty)
	}
	// A renderer Info fallback line must not promise Vulkan success.
	info := formatVivaDiagnostic(diagnostics.Event{Level: diagnostics.Info, Subsystem: "render", Code: "cpu-fallback", Message: "the window draws on the CPU", Attrs: []diagnostics.Attr{diagnostics.String("reason", "no device")}})
	if strings.Contains(strings.ToLower(info), "vulkan") {
		t.Errorf("cpu-fallback Info line promised Vulkan: %q", info)
	}
}

func TestInstallVivaDiagnosticsCapturesAndUninstalls(t *testing.T) {
	cleanup, exclusive := installVivaDiagnostics(func(string) {})
	defer cleanup()
	if !exclusive {
		t.Fatal("clean process should install exclusively")
	}
	var mu sync.Mutex
	lines := []string{}
	// Re-install with a capture writer after releasing the first clean install.
	cleanup()
	diagnostics.SetHandler(nil)
	cleanup, exclusive = installVivaDiagnostics(func(line string) {
		mu.Lock()
		lines = append(lines, line)
		mu.Unlock()
	})
	if !exclusive {
		t.Fatal("second clean install should be exclusive")
	}
	diagnostics.Report(diagnostics.Info, "window", "xcb-fallback", "using XCB because Wayland is unavailable",
		diagnostics.String("reason", "no socket"))
	diagnostics.Report(diagnostics.Info, "render", "cpu-fallback", "the window draws on the CPU",
		diagnostics.String("reason", "no Vulkan device"))
	// Debug events stay out even if the ambient Viva level was raised.
	diagnostics.Report(diagnostics.Debug, "render", "first-frame", "first frame presented")
	diagnostics.Report(diagnostics.Error, "render", "device-lost", "the graphics device was lost")
	cleanup()
	cleanup() // idempotent
	diagnostics.Report(diagnostics.Info, "window", "after-close", "must not be logged")

	mu.Lock()
	defer mu.Unlock()
	if len(lines) != 3 {
		t.Fatalf("captured %d lines, want 3: %q", len(lines), lines)
	}
	want := []string{
		"vivaterm: viva info window/xcb-fallback: using XCB because Wayland is unavailable reason=\"no socket\"",
		"vivaterm: viva info render/cpu-fallback: the window draws on the CPU reason=\"no Vulkan device\"",
		"vivaterm: viva error render/device-lost: the graphics device was lost",
	}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line %d = %q, want %q", i, lines[i], w)
		}
	}
	if diagnostics.Enabled(diagnostics.Error) {
		t.Error("cleanup left our Viva handler installed")
	}
}

func TestInstallVivaDiagnosticsPreservesExistingListenerAndLevel(t *testing.T) {
	diagnostics.SetHandler(nil)
	diagnostics.Capture(0)
	diagnostics.SetLevel(diagnostics.Debug)
	defer func() {
		diagnostics.SetHandler(nil)
		diagnostics.SetLevel(diagnostics.Info)
	}()
	seen := 0
	diagnostics.SetHandler(func(diagnostics.Event) { seen++ })
	var captured []string
	cleanup, exclusive := installVivaDiagnostics(func(line string) { captured = append(captured, line) })
	if exclusive {
		t.Fatal("existing handler must not be treated as exclusive")
	}
	diagnostics.Report(diagnostics.Info, "window", "existing", "kept")
	if seen != 1 {
		t.Fatalf("existing handler saw %d events, want 1", seen)
	}
	cleanup()
	diagnostics.Report(diagnostics.Debug, "render", "debug", "still reaches existing handler at Debug level")
	if seen != 2 {
		t.Fatalf("cleanup removed the existing handler or level: seen=%d", seen)
	}
	if len(captured) != 0 {
		t.Errorf("non-exclusive install captured lines: %q", captured)
	}
}

func TestOpenLogFailureDoesNotInstallVivaHandler(t *testing.T) {
	diagnostics.SetHandler(nil)
	diagnostics.Capture(0)
	diagnostics.SetLevel(diagnostics.Info)
	if diagnostics.Enabled(diagnostics.Error) {
		t.Fatal("test setup already has a Viva listener")
	}
	oldWriter := log.Writer()
	cleanup := startDesktopLog(func() (*os.File, error) { return nil, errors.New("open log failed") })
	if diagnostics.Enabled(diagnostics.Error) {
		t.Fatal("OpenLog failure still installed the Viva diagnostics handler")
	}
	if log.Writer() != oldWriter {
		t.Fatal("OpenLog failure changed the standard logger writer")
	}
	diagnostics.Report(diagnostics.Error, "render", "device-lost", "must stay silent")
	cleanup()
	cleanup()
	if log.Writer() != oldWriter {
		t.Fatal("failed-log cleanup changed the standard logger writer")
	}
	diagnostics.SetLevel(diagnostics.Info)
}

func TestStartDesktopLogWritesVivaDiagnosticsToLogFile(t *testing.T) {
	diagnostics.SetHandler(nil)
	diagnostics.Capture(0)
	diagnostics.SetLevel(diagnostics.Info)
	oldWriter := log.Writer()
	path := t.TempDir() + "/vivaterm.log"
	cleanup := startDesktopLog(func() (*os.File, error) {
		return os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	})
	if !diagnostics.Enabled(diagnostics.Error) {
		t.Fatal("successful OpenLog did not install Viva diagnostics")
	}
	diagnostics.Report(diagnostics.Info, "window", "xcb-fallback", "using XCB because Wayland is unavailable",
		diagnostics.String("reason", "no socket"))
	// A duplicate inside the repeat window must be flushed by cleanup before
	// the log file is restored and closed.
	diagnostics.Report(diagnostics.Info, "window", "xcb-fallback", "using XCB because Wayland is unavailable",
		diagnostics.String("reason", "no socket"))
	cleanup()
	cleanup() // idempotent, must not restore/close twice
	if log.Writer() != oldWriter {
		t.Error("startDesktopLog cleanup did not restore the previous log writer")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "vivaterm: viva info window/xcb-fallback: using XCB because Wayland is unavailable reason=\"no socket\"") {
		t.Errorf("log file = %q, want the Viva diagnostic line", text)
	}
	if !strings.Contains(text, "vivaterm: viva info window/xcb-fallback: using XCB because Wayland is unavailable reason=\"no socket\" (suppressed 1 repeats)") {
		t.Errorf("log file = %q, want the cleanup-flushed suppressed summary", text)
	}
	if diagnostics.Enabled(diagnostics.Error) {
		t.Error("startDesktopLog cleanup left the Viva handler installed")
	}
}

func TestVivaDiagnosticSinkFiltersDebug(t *testing.T) {
	var mu sync.Mutex
	lines := []string{}
	s := newVivaDiagnosticSink(func(line string) {
		mu.Lock()
		lines = append(lines, line)
		mu.Unlock()
	})
	s.handle(diagnostics.Event{Level: diagnostics.Debug, Subsystem: "render", Code: "first-frame", Message: "first frame"})
	mu.Lock()
	defer mu.Unlock()
	if len(lines) != 0 {
		t.Fatalf("Debug event reached the desktop sink: %q", lines)
	}
}

func TestVivaDiagnosticSinkRateLimitBoundaryAndInterrupt(t *testing.T) {
	now := time.Unix(100, 0)
	var mu sync.Mutex
	lines := []string{}
	s := newVivaDiagnosticSink(func(line string) {
		mu.Lock()
		lines = append(lines, line)
		mu.Unlock()
	})
	s.now = func() time.Time { return now }
	eventA := diagnostics.Event{Level: diagnostics.Info, Subsystem: "render", Code: "cpu-fallback", Message: "cpu"}
	eventB := diagnostics.Event{Level: diagnostics.Warn, Subsystem: "render", Code: "renderer-env", Message: "bad env"}
	s.handle(eventA)
	now = now.Add(100 * time.Millisecond)
	s.handle(eventA)
	s.handle(eventA)
	now = now.Add(100 * time.Millisecond)
	s.handle(eventB) // interrupts burst: flush A summary, then B
	now = now.Add(vivaDiagnosticRepeatWindow)
	s.handle(eventB) // exact boundary is allowed again
	now = now.Add(10 * time.Millisecond)
	s.handle(eventB) // suppressed, flushed on cleanup
	s.flush()
	s.flush() // no duplicate summary

	mu.Lock()
	got := append([]string(nil), lines...)
	mu.Unlock()
	want := []string{
		"vivaterm: viva info render/cpu-fallback: cpu",
		"vivaterm: viva info render/cpu-fallback: cpu (suppressed 2 repeats)",
		"vivaterm: viva warn render/renderer-env: bad env",
		"vivaterm: viva warn render/renderer-env: bad env",
		"vivaterm: viva warn render/renderer-env: bad env (suppressed 1 repeats)",
	}
	if len(got) != len(want) {
		t.Fatalf("lines = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestVivaDiagnosticSinkConcurrentSafe(t *testing.T) {
	var mu sync.Mutex
	lines := []string{}
	s := newVivaDiagnosticSink(func(line string) {
		mu.Lock()
		lines = append(lines, line)
		mu.Unlock()
	})
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				s.handle(diagnostics.Event{
					Level: diagnostics.Info, Subsystem: "render", Code: "test",
					Message: "concurrent", Attrs: []diagnostics.Attr{diagnostics.Int("i", int64(i*100+j))},
				})
			}
		}(i)
	}
	wg.Wait()
	s.flush()
	mu.Lock()
	got := len(lines)
	mu.Unlock()
	if got != 16*20 {
		t.Fatalf("concurrent distinct events = %d, want %d", got, 16*20)
	}
}

func TestVivaDiagnosticSinkPanicDoesNotCrash(t *testing.T) {
	s := newVivaDiagnosticSink(func(string) { panic("writer failed") })
	s.handle(diagnostics.Event{Level: diagnostics.Error, Subsystem: "render", Code: "device-lost", Message: "lost"})
	// A handler installed in Viva is also protected by Viva's dispatch recover.
	cleanup, _ := installVivaDiagnostics(func(string) { panic("writer failed") })
	defer cleanup()
	diagnostics.Report(diagnostics.Error, "render", "device-lost", "lost again")
}

func TestVivaDiagnosticSinkSameKeyConcurrent(t *testing.T) {
	var mu sync.Mutex
	lines := []string{}
	s := newVivaDiagnosticSink(func(line string) {
		mu.Lock()
		lines = append(lines, line)
		mu.Unlock()
	})
	s.now = func() time.Time { return time.Unix(200, 0) }
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.handle(diagnostics.Event{Level: diagnostics.Warn, Subsystem: "render", Code: "device-recovered", Message: "same"})
		}()
	}
	wg.Wait()
	mu.Lock()
	before := len(lines)
	mu.Unlock()
	if before != 1 {
		t.Fatalf("same-key concurrent events logged %d lines, want 1", before)
	}
	s.flush()
	mu.Lock()
	defer mu.Unlock()
	if len(lines) != 2 || !strings.Contains(lines[1], "(suppressed 49 repeats)") {
		t.Fatalf("flush lines = %q, want suppressed summary", lines)
	}
}
