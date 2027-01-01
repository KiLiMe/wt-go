//go:build linux || darwin

package desktop

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/profile"
	"vivaterm/internal/store"
	"vivaterm/internal/terminal"
	"vivaterm/locales"
)

// clipboardScript writes a shell script that waits briefly for the test to
// seed the headless clipboard, emits out, prints a marker while waiting for
// the reply, reads replyLen bytes into replyPath, and prints DONE.
func clipboardScript(t *testing.T, out string, replyLen int) (script, reply string) {
	t.Helper()
	dir := t.TempDir()
	reply = filepath.Join(dir, "reply")
	script = filepath.Join(dir, "script.sh")
	body := "#!/bin/sh\n" +
		"sleep 0.15\n" +
		"stty raw -echo 2>/dev/null || true\n" +
		"printf " + shellQuotePath(out) + "\n" +
		"printf 'STILL-WORKING\\r\\n'\n" +
		"dd bs=1 count=" + strconv.Itoa(replyLen) + " of=" + shellQuotePath(reply) + " 2>/dev/null\n" +
		"printf 'DONE\\r\\n'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return script, reply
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

func TestClipboardReadPoliciesDesktop(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const allowReply = "\x1b]52;c;aGVsbG8=\x1b\\"
	const denyReply = "\x1b]52;c;\x1b\\"
	const query = "\033]52;c;?\033\\"
	for _, tc := range []struct {
		name  string
		read  string
		reply string
	}{
		{"allow", "allow", allowReply},
		{"deny", "deny", denyReply},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			cfg := store.Default()
			cfg.Language = "en"
			cfg.ClipboardRead = tc.read
			cfg.ConfirmClose = store.ConfirmNever
			script, file := clipboardScript(t, query, len(tc.reply))
			w, s := openTest(t, cfg, "/bin/sh", script)
			s.Driver().SetClipboard("hello")
			view := w.active()
			if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "DONE") }) {
				t.Fatalf("script did not finish: %q", view.Session.Contents())
			}
			waitReplyFile(t, file, tc.reply)
			if w.question != nil {
				t.Fatalf("policy %s showed a prompt", tc.read)
			}
		})
	}
}

func TestClipboardReadAskPrompt(t *testing.T) {
	const allowReply = "\x1b]52;c;aGVsbG8=\x1b\\"
	const denyReply = "\x1b]52;c;\x1b\\"
	const query = "\033]52;c;?\033\\"
	for _, tc := range []struct {
		name  string
		click string
		keys  string
		reply string
	}{
		{"allow", locales.Allow(), "", allowReply},
		{"deny", locales.ClipboardReadDeny(), "", denyReply},
		{"escape", "", "esc", denyReply},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			cfg := store.Default()
			cfg.Language = "en"
			cfg.ClipboardRead = "ask"
			cfg.ConfirmClose = store.ConfirmNever
			script, file := clipboardScript(t, query, len(tc.reply))
			w, s := openTest(t, cfg, "/bin/sh", script)
			s.Driver().SetClipboard("hello")
			view := w.active()
			if !pumpUntil(t, s, func() bool { return w.question != nil }) {
				t.Fatalf("no clipboard prompt; screen %q", view.Session.Contents())
			}
			if w.question.title != locales.ClipboardReadTitle() || !strings.Contains(w.question.body, "hello") {
				t.Fatalf("prompt = %+v", w.question)
			}
			if !strings.Contains(view.Session.Contents(), "STILL-WORKING") {
				t.Fatalf("terminal did not render behind prompt: %q", view.Session.Contents())
			}
			if data, _ := os.ReadFile(file); len(data) != 0 {
				t.Fatalf("reply written before answer: %q", data)
			}
			if tc.click != "" {
				n, ok := findNode(s, tc.click, gfx.RoleButton, 0)
				if !ok {
					t.Fatalf("button %q not found", tc.click)
				}
				clickNode(t, s, n)
			} else {
				if err := s.Keys(tc.keys); err != nil {
					t.Fatal(err)
				}
				s.Frame()
			}
			if w.question != nil {
				t.Fatalf("prompt remained after %s", tc.name)
			}
			if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "DONE") }) {
				t.Fatalf("script did not finish: %q", view.Session.Contents())
			}
			waitReplyFile(t, file, tc.reply)
		})
	}
}

func TestClipboardReadAskQueueAndTabCloseCleanup(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const allowReply = "\x1b]52;c;aGVsbG8=\x1b\\"
	const primaryReply = "\x1b]52;p;aGVsbG8=\x1b\\"
	const both = allowReply + primaryReply
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ClipboardRead = "ask"
	cfg.ConfirmClose = store.ConfirmNever
	script, file := clipboardScript(t, "\033]52;c;?\033\\\033]52;p;?\033\\", len(both))
	w, s := openTest(t, cfg, "/bin/sh", script)
	s.Driver().SetClipboard("hello")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return w.question != nil && view.Session.PendingClipboardCount() == 2 }) {
		t.Fatalf("pending reads = %d, screen %q", view.Session.PendingClipboardCount(), view.Session.Contents())
	}
	n, ok := findNode(s, locales.Allow(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("Allow button not found")
	}
	clickNode(t, s, n)
	s.Frame()
	if w.question == nil || view.Session.PendingClipboardCount() != 1 {
		t.Fatalf("after first answer: question=%v pending=%d", w.question != nil, view.Session.PendingClipboardCount())
	}
	n, ok = findNode(s, locales.Allow(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("Allow button not found for second read")
	}
	clickNode(t, s, n)
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "DONE") }) {
		t.Fatalf("script did not finish: %q", view.Session.Contents())
	}
	waitReplyFile(t, file, both)
}

func TestClipboardReadAskTabCloseCleanup(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const query = "\033]52;c;?\033\\"
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ClipboardRead = "ask"
	cfg.ConfirmClose = store.ConfirmNever
	script, _ := clipboardScript(t, query, 17)
	w, s := openTest(t, cfg, "/bin/sh", script)
	s.Driver().SetClipboard("hello")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return w.question != nil }) {
		t.Fatal("window showed no prompt")
	}
	w.closeTab(0)
	if w.question != nil || view.Session.PendingClipboardCount() != 0 {
		t.Fatalf("closing tab left question=%v pending=%d", w.question != nil, view.Session.PendingClipboardCount())
	}
	s.Frame()
	if w.question != nil {
		t.Fatal("closed tab's clipboard prompt came back")
	}
}

func TestClipboardReadAskCleansOnProgramExit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ClipboardRead = "ask"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf '\033]52;c;?\033\\'; exit 0")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return view.Session.Ended() }) {
		t.Fatal("program did not exit")
	}
	for range 3 {
		s.Frame()
	}
	if w.question != nil || view.Session.PendingClipboardCount() != 0 {
		t.Fatalf("exit left question=%v pending=%d", w.question != nil, view.Session.PendingClipboardCount())
	}
}

func TestClipboardReadAskAnswerUsesCurrentClipboard(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	query := "\033]52;c;?\033\\"
	world := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("world")) + "\x1b\\"
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ClipboardRead = "ask"
	cfg.ConfirmClose = store.ConfirmNever
	script, file := clipboardScript(t, query, len(world))
	w, s := openTest(t, cfg, "/bin/sh", script)
	s.Driver().SetClipboard("hello")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return w.question != nil }) {
		t.Fatalf("no clipboard prompt; screen %q", view.Session.Contents())
	}
	if !strings.Contains(w.question.body, "hello") {
		t.Fatalf("prompt preview = %q, want request-time hello", w.question.body)
	}
	s.Driver().SetClipboard("world")
	// The preview stays the request-time snapshot, but Allow answers with
	// what the clipboard holds when the user answers.
	if !strings.Contains(w.question.body, "hello") {
		t.Fatalf("preview changed while open: %q", w.question.body)
	}
	n, ok := findNode(s, locales.Allow(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("Allow button not found")
	}
	clickNode(t, s, n)
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "DONE") }) {
		t.Fatalf("script did not finish: %q", view.Session.Contents())
	}
	waitReplyFile(t, file, world)
}

func TestClipboardPreview(t *testing.T) {
	long := strings.Repeat("x", 250)
	for _, tc := range []struct {
		name   string
		prompt terminal.ClipboardPrompt
		want   string
	}{
		{"long", terminal.ClipboardPrompt{Text: long}, strings.Repeat("x", 200) + "…"},
		{"one line", terminal.ClipboardPrompt{Text: "a\nb\tc\r"}, "a b c "},
		{"mimes", terminal.ClipboardPrompt{Mimes: []string{"text/plain", "image/png"}}, "text/plain image/png"},
		{"empty", terminal.ClipboardPrompt{}, locales.ClipboardReadEmpty()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := clipboardPreview(tc.prompt)
			if got != tc.want {
				t.Fatalf("clipboardPreview = %q, want %q", got, tc.want)
			}
			if tc.name == "long" && len([]rune(got)) != 201 {
				t.Fatalf("long preview is %d runes, want 201", len([]rune(got)))
			}
		})
	}
}

func TestClipboardReadAskBackgroundTabWaitsAndWindowCloseCleans(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ClipboardRead = "ask"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)
	dir := t.TempDir()
	gate := filepath.Join(dir, "go")
	reply := filepath.Join(dir, "reply")
	script := filepath.Join(dir, "bg.sh")
	query := "\033]52;c;?\033\\"
	body := "#!/bin/sh\n" +
		"while [ ! -f " + shellQuotePath(gate) + " ]; do sleep 0.01; done\n" +
		"stty raw -echo 2>/dev/null || true\n" +
		"printf " + shellQuotePath(query) + "\n" +
		"printf 'STILL\\r\\n'\n" +
		"dd bs=1 count=17 of=" + shellQuotePath(reply) + " 2>/dev/null\n" +
		"printf 'DONE\\r\\n'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.openTabIn(profile.Profile{ID: "bg", Name: "BG", Command: "/bin/sh", Args: []string{script}}, ""); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	bgTab := w.tabs.Tabs[w.tabs.Active]
	viewBG := w.views.Get(bgTab.Focus.ID)
	if viewBG == nil {
		t.Fatal("background tab has no view")
	}
	w.activateTab(0)
	s.Frame()
	if err := os.WriteFile(gate, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return viewBG.Session.PendingClipboardCount() == 1 }) {
		t.Fatalf("background tab pending = %d, screen %q", viewBG.Session.PendingClipboardCount(), viewBG.Session.Contents())
	}
	if w.question != nil {
		t.Fatal("background tab opened a prompt while another tab was active")
	}
	w.activateTab(1)
	if !pumpUntil(t, s, func() bool { return w.question != nil && w.questionClipboard == viewBG.Session }) {
		t.Fatal("switching to the tab with a pending read did not open its prompt")
	}
	w.Close()
	if w.question != nil {
		t.Fatal("window close left a clipboard prompt")
	}
	if n := viewBG.Session.PendingClipboardCount(); n != 0 {
		t.Fatalf("window close left %d pending read(s)", n)
	}
}
