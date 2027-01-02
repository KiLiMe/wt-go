package desktop

import (
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vivaui/viva/diagnostics"
)

// vivaDiagnosticRepeatWindow suppresses identical Viva diagnostics repeated
// faster than once a second, so a retrying renderer/backend cannot fill
// vivaterm.log.
const vivaDiagnosticRepeatWindow = time.Second

// vivaDiagnosticSink formats Viva framework diagnostics into the one-line
// vivaterm.log format. The handler runs synchronously on the reporting
// goroutine and serializes its log writes; a slow filesystem or stderr can
// therefore slow that goroutine. There is deliberately no background queue:
// Viva already bounds its event rate, and a queue would need a lifecycle and
// exit flush beyond this small bridge.
type vivaDiagnosticSink struct {
	logf func(string)
	now  func() time.Time

	writeMu sync.Mutex

	mu         sync.Mutex
	lastKey    string
	lastAt     time.Time
	suppressed int
}

func newVivaDiagnosticSink(logf func(string)) *vivaDiagnosticSink {
	if logf == nil {
		logf = func(line string) { log.Print(line) }
	}
	return &vivaDiagnosticSink{logf: logf, now: time.Now}
}

func sanitizeDiagnosticText(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	r := strings.NewReplacer("\r", " ", "\n", " ")
	return r.Replace(s)
}

func formatDiagnosticKey(key string) string {
	clean := sanitizeDiagnosticText(key)
	if clean == "" {
		return strconv.Quote(clean)
	}
	for _, r := range clean {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '.' || r == '-') {
			return strconv.Quote(clean)
		}
	}
	return clean
}

func formatDiagnosticValue(v diagnostics.Value) string {
	switch v.Kind() {
	case diagnostics.KindInt:
		return strconv.FormatInt(v.Int64(), 10)
	case diagnostics.KindFloat:
		return strconv.FormatFloat(v.Float64(), 'g', -1, 64)
	case diagnostics.KindBool:
		return strconv.FormatBool(v.Bool())
	default:
		return strconv.Quote(v.Text())
	}
}

// formatVivaDiagnostic writes one event as:
//
//	vivaterm: viva <level> <subsystem>/<code>: <message> key=value ...
//
// Viva's own event fields are trusted internal values, but every text field is
// still single-lined (or quoted for attributes) so one event remains one log
// line and cannot forge a fault line.
func formatVivaDiagnostic(event diagnostics.Event) string {
	topic := sanitizeDiagnosticText(event.Subsystem)
	if code := sanitizeDiagnosticText(event.Code); code != "" {
		topic += "/" + code
	}
	var b strings.Builder
	b.WriteString("vivaterm: viva ")
	b.WriteString(event.Level.String())
	b.WriteByte(' ')
	b.WriteString(topic)
	b.WriteString(": ")
	b.WriteString(sanitizeDiagnosticText(event.Message))
	for _, attr := range event.Attrs {
		b.WriteByte(' ')
		b.WriteString(formatDiagnosticKey(attr.Key))
		b.WriteByte('=')
		b.WriteString(formatDiagnosticValue(attr.Value))
	}
	return b.String()
}

func (s *vivaDiagnosticSink) emit(line string) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	// Viva already recovers a panicking handler; keep direct callers safe too.
	defer func() { _ = recover() }()
	s.logf(line)
}

func withSuppressed(line string, n int) string {
	if n <= 0 {
		return line
	}
	return line + " (suppressed " + strconv.Itoa(n) + " repeats)"
}

func (s *vivaDiagnosticSink) handle(event diagnostics.Event) {
	// Our bridge is Info and above even if a caller configured Viva for Debug:
	// first-frame/window-stats are developer noise for vivaterm.log.
	if event.Level < diagnostics.Info {
		return
	}
	line := formatVivaDiagnostic(event)
	now := s.now()
	s.mu.Lock()
	if line == s.lastKey {
		if now.Sub(s.lastAt) < vivaDiagnosticRepeatWindow {
			s.suppressed++
			s.mu.Unlock()
			return
		}
		n := s.suppressed
		s.lastAt, s.suppressed = now, 0
		s.mu.Unlock()
		s.emit(withSuppressed(line, n))
		return
	}
	summary := ""
	if s.lastKey != "" && s.suppressed > 0 {
		// A different event interrupts a burst: flush its suppressed count
		// once instead of silently dropping it.
		summary = withSuppressed(s.lastKey, s.suppressed)
	}
	s.lastKey, s.lastAt, s.suppressed = line, now, 0
	s.mu.Unlock()
	if summary != "" {
		s.emit(summary)
	}
	s.emit(line)
}

// flush writes a pending suppressed-repeat summary, called once while
// uninstalling (after the handler is detached from Viva).
func (s *vivaDiagnosticSink) flush() {
	s.mu.Lock()
	summary := ""
	if s.lastKey != "" && s.suppressed > 0 {
		summary = withSuppressed(s.lastKey, s.suppressed)
		s.suppressed = 0
	}
	s.mu.Unlock()
	if summary != "" {
		s.emit(summary)
	}
}

var (
	vivaDiagnosticsMu     sync.Mutex
	vivaDiagnosticsActive *vivaDiagnosticSink
)

// installVivaDiagnostics connects Viva's structured diagnostics stream to the
// desktop log. It returns the cleanup function and whether this call was the
// exclusive installer. Viva v0.7.2 has no getter for the installed handler or
// level: the bridge therefore leaves the level alone and refuses to replace an
// existing listener (detected through Enabled(Error)), so an external handler
// or capture buffer is never deleted on cleanup.
//
// CLI diag/mcp never calls this; only the window startup path after
// vivaterm.log is open does. Info keeps window backend fallback
// (xcb-fallback) and renderer warnings/fallbacks (cpu-fallback, renderer-env,
// device errors) while the bridge filters Debug first-frame/window-stats.
func installVivaDiagnostics(logf func(string)) (cleanup func(), exclusive bool) {
	sink := newVivaDiagnosticSink(logf)
	vivaDiagnosticsMu.Lock()
	defer vivaDiagnosticsMu.Unlock()
	if vivaDiagnosticsActive != nil || diagnostics.Enabled(diagnostics.Error) {
		return func() {}, false
	}
	diagnostics.SetHandler(sink.handle)
	vivaDiagnosticsActive = sink
	return func() {
		vivaDiagnosticsMu.Lock()
		if vivaDiagnosticsActive != sink {
			vivaDiagnosticsMu.Unlock()
			return
		}
		diagnostics.SetHandler(nil)
		vivaDiagnosticsActive = nil
		vivaDiagnosticsMu.Unlock()
		sink.flush()
	}, true
}
