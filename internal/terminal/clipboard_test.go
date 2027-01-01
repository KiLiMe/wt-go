//go:build linux || darwin

package terminal

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vivaterm/internal/terminal/pty"
)

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// startClipboardScript runs a script that emits out, then reads exactly bytes
// bytes of the terminal's reply into a file and prints DONE.
func startClipboardScript(t *testing.T, out string, bytes int, hooks Hooks) (*Session, string) {
	t.Helper()
	return startClipboardScriptOpt(t, out, bytes, hooks, false)
}

func startClipboardScriptOpt(t *testing.T, out string, bytes int, hooks Hooks, linger bool) (*Session, string) {
	t.Helper()
	dir := t.TempDir()
	reply := filepath.Join(dir, "reply")
	script := filepath.Join(dir, "script.sh")
	body := "#!/bin/sh\n" +
		"stty raw -echo 2>/dev/null || true\n" +
		"printf " + shellQuote(out) + "\n" +
		"printf 'READY\\r\\n'\n" +
		"dd bs=1 count=" + strconv.Itoa(bytes) + " of=" + shellQuote(reply) + " 2>/dev/null\n" +
		"printf 'DONE\\r\\n'\n"
	if linger {
		body += "sleep 1\n"
	}
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := StartWith(pty.Options{Path: "/bin/sh", Args: []string{"sh", script}}, hooks, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	t.Cleanup(s.Close)
	return s, reply
}

func waitClipboardPending(t *testing.T, s *Session) ClipboardPrompt {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.Drain()
		if p, ok := s.PendingClipboard(); ok {
			return p
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for clipboard prompt; screen %q", s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
}

func waitReplyFile(t *testing.T, path, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil && string(data) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("reply file = %q err=%v, want %q", data, err, want)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestClipboardReadPolicies(t *testing.T) {
	const allowReply = "\x1b]52;c;aGVsbG8=\x1b\\"
	const denyReply = "\x1b]52;c;\x1b\\"
	const query = "\033]52;c;?\033\\"
	for _, tc := range []struct {
		name  string
		hooks Hooks
		reply string
	}{
		{"allow", Hooks{ClipboardRead: func() (string, error) { return "hello", nil }}, allowReply},
		{"deny", Hooks{ClipboardDeny: true}, denyReply},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, file := startClipboardScript(t, query, len(tc.reply), tc.hooks)
			waitContent(t, s, "READY")
			waitReplyFile(t, file, tc.reply)
			waitContent(t, s, "DONE")
		})
	}
}

func TestClipboardReadAskAllowDenyAndOrder(t *testing.T) {
	const allowReply = "\x1b]52;c;aGVsbG8=\x1b\\"
	const denyReply = "\x1b]52;c;\x1b\\"
	const query = "\033]52;c;?\033\\"
	// Reads are answered in order: an OSC 52 reply carries no id.
	const twoQueries = query + "\033]52;p;?\033\\"
	const primaryReply = "\x1b]52;p;aGVsbG8=\x1b\\"
	const both = allowReply + primaryReply
	hooks := Hooks{AskClipboard: true, ClipboardRead: func() (string, error) { return "hello", nil }}
	s, file := startClipboardScript(t, twoQueries, len(both), hooks)
	waitContent(t, s, "READY")
	if n := s.PendingClipboardCount(); n != 2 {
		t.Fatalf("pending reads = %d, want 2", n)
	}
	first := waitClipboardPending(t, s)
	if first.Text != "hello" || first.Primary || len(first.Mimes) == 0 {
		t.Fatalf("first prompt = %+v", first)
	}
	if data, _ := os.ReadFile(file); len(data) != 0 {
		t.Fatalf("an unanswered read wrote %q", data)
	}
	if !s.AnswerClipboard(true) {
		t.Fatal("answer first read failed")
	}
	second := waitClipboardPending(t, s)
	if !second.Primary {
		t.Fatalf("second prompt = %+v, want primary", second)
	}
	if !s.AnswerClipboard(true) {
		t.Fatal("answer second read failed")
	}
	if _, ok := s.PendingClipboard(); ok {
		t.Fatal("pending read remained after answering both")
	}
	if s.AnswerClipboard(true) {
		t.Fatal("answer with no pending read reported true")
	}
	waitReplyFile(t, file, both)
	waitContent(t, s, "DONE")

	// Denying answers with the library's refusal and leaves the selection
	// clipboard untouched.
	s2, file2 := startClipboardScript(t, query, len(denyReply), hooks)
	waitContent(t, s2, "READY")
	waitClipboardPending(t, s2)
	if !s2.AnswerClipboard(false) {
		t.Fatal("deny read failed")
	}
	waitReplyFile(t, file2, denyReply)
}

func TestClipboardReadAskKitty(t *testing.T) {
	// OSC 5522 read for text/plain, answered through the same prompt queue.
	read := "\033[?5522h\033]5522;type=read;dGV4dC9wbGFpbg==\033\\"
	want := "\x1b]5522;type=read:status=OK\x1b\\" +
		"\x1b]5522;type=read:status=DATA:mime=dGV4dC9wbGFpbg==;aGVsbG8=\x1b\\" +
		"\x1b]5522;type=read:status=DONE\x1b\\"
	hooks := Hooks{AskClipboard: true, ClipboardRead: func() (string, error) { return "hello", nil }}
	s, file := startClipboardScript(t, read, len(want), hooks)
	waitContent(t, s, "READY")
	p := waitClipboardPending(t, s)
	if len(p.Mimes) != 1 || p.Mimes[0] != "text/plain" {
		t.Fatalf("kitty prompt = %+v", p)
	}
	if !s.AnswerClipboard(true) {
		t.Fatal("answer kitty read failed")
	}
	waitReplyFile(t, file, want)
}

func TestSessionCloseConcurrent(t *testing.T) {
	s, err := Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", "cat"}}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 3 {
				s.Close()
			}
		}()
	}
	wg.Wait()
	waitEnded(t, s, 3*time.Second)
	s.Close()
}

func TestSessionSelectAllAndClearScreen(t *testing.T) {
	s, err := Start(pty.Options{
		Path: "/bin/sh",
		Args: []string{"sh", "-c", "printf 'first-line\\r\\n'; seq 1 40; printf 'last-line\\r\\n'; cat"},
	}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	defer s.Close()
	waitContent(t, s, "last-line")
	text := s.SelectAll()
	if !strings.Contains(text, "first-line") || !strings.Contains(text, "20") || !strings.Contains(text, "last-line") {
		t.Fatalf("SelectAll missed scrollback: %q", text)
	}
	if s.screen.ScrollbackRows() == 0 {
		t.Fatal("test output produced no scrollback rows")
	}
	if s.AltScreen() {
		t.Fatal("main screen reported as alternate")
	}
	if !s.ClearScreen() {
		t.Fatal("ClearScreen refused on the main screen")
	}
	if got := s.Contents(); strings.Contains(got, "first-line") || strings.Contains(got, "last-line") {
		t.Fatalf("ClearScreen left old output: %q", got)
	}
	if got := s.SelectAll(); strings.Contains(got, "first-line") || strings.Contains(got, "20") || strings.Contains(got, "last-line") {
		t.Fatalf("ClearScreen left scrollback in SelectAll: %q", got)
	}
	if rows := s.screen.ScrollbackRows(); rows != 0 {
		t.Fatalf("ClearScreen left %d scrollback rows", rows)
	}
	// The alternate screen belongs to a full-screen program and is left alone.
	s.screen.Write([]byte("\x1b[?1049h\x1b[2J"))
	if !s.AltScreen() {
		t.Fatal("alternate screen not entered")
	}
	if s.ClearScreen() {
		t.Fatal("ClearScreen cleared the alternate screen")
	}
}
