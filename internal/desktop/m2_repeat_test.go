//go:build linux || darwin

package desktop

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/store"
	"vivaterm/locales"
)

// TestRepeatEnterDoesNotAllowQueuedClipboardReads covers P1: holding Enter on
// the clipboard prompt allows one read and the repeats are swallowed, never
// answering the next queued prompt until a fresh press.
func TestRepeatEnterDoesNotAllowQueuedClipboardReads(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	hello := base64.StdEncoding.EncodeToString([]byte("hello"))
	allowReply := "\x1b]52;c;" + hello + "\x1b\\"
	both := allowReply + allowReply
	query := "\x1b]52;c;?\x1b\\\x1b]52;c;?\x1b\\"
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ClipboardRead = "ask"
	cfg.ConfirmClose = store.ConfirmNever
	script, file := clipboardScript(t, query, len(both))
	w, s := openTest(t, cfg, "/bin/sh", script)
	s.Driver().SetClipboard("hello")
	view := w.active()
	if !pumpUntil(t, s, func() bool {
		return w.question != nil && view.Session.PendingClipboardCount() == 2
	}) {
		t.Fatalf("pending = %d, question = %v", view.Session.PendingClipboardCount(), w.question != nil)
	}
	if res := w.key(gfx.KeyEvent{Key: gfx.KeyEnter}); !res.Handled {
		t.Fatal("first Enter was not handled")
	}
	if !pumpUntil(t, s, func() bool {
		return w.question != nil && view.Session.PendingClipboardCount() == 1
	}) {
		t.Fatalf("after first Enter: question=%v pending=%d", w.question != nil, view.Session.PendingClipboardCount())
	}
	if res := w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true}); !res.Handled {
		t.Fatal("repeat Enter was not swallowed")
	}
	s.Frame()
	if w.question == nil || view.Session.PendingClipboardCount() != 1 {
		t.Fatalf("repeat Enter answered the second prompt: question=%v pending=%d", w.question != nil, view.Session.PendingClipboardCount())
	}
	// Release clears the swallow; the next fresh Enter answers the second read.
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Release: true})
	if res := w.key(gfx.KeyEvent{Key: gfx.KeyEnter}); !res.Handled {
		t.Fatal("fresh Enter was not handled")
	}
	if !pumpUntil(t, s, func() bool {
		return w.question == nil && view.Session.PendingClipboardCount() == 0
	}) {
		t.Fatalf("fresh Enter did not answer second read: question=%v pending=%d", w.question != nil, view.Session.PendingClipboardCount())
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "DONE") }) {
		t.Fatalf("script did not finish: %q", view.Session.Contents())
	}
	waitReplyFile(t, file, both)
}

// TestRepeatEnterDoesNotConfirmMultilinePaste covers P1: Enter activating the
// Paste menu item opens the multiline confirmation; the same held Enter's
// repeats must not confirm it.
func TestRepeatEnterDoesNotConfirmMultilinePaste(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.PasteMultilineConfirm = true
	w, s := openTest(t, cfg, "/bin/sh", "-c", "while IFS= read -r line; do printf 'got=%s\r\n' \"$line\"; done")
	view := w.active()
	s.Driver().SetClipboard("one\ntwo\n")
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	w.openTerminalMenu(view, b.X+cw*2, b.Y+ch/2)
	if !pumpUntil(t, s, func() bool { return w.termMenu != nil && w.termMenu.snapshotDone }) {
		t.Fatal("terminal menu snapshot did not arrive")
	}
	s.Frame()
	items := w.terminalMenuItems(w.termMenu)
	paste := -1
	for i, it := range items {
		if it.label == locales.Paste() {
			paste = i
		}
	}
	if paste < 0 {
		t.Fatalf("Paste item missing (items %+v)", items)
	}
	if w.termMenu.selected != paste {
		w.key(gfx.KeyEvent{Key: gfx.KeyUp})
	}
	if w.termMenu.selected != paste {
		t.Fatalf("selected = %d, want Paste %d (items %+v)", w.termMenu.selected, paste, items)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter})
	if w.termMenu != nil {
		t.Fatal("menu remained after activating Paste")
	}
	if !pumpUntil(t, s, func() bool { return w.question != nil }) {
		t.Fatal("menu Enter did not open paste confirmation")
	}
	if w.question.title != locales.ConfirmPasteTitle() {
		t.Fatalf("menu Enter opened the wrong question: %+v", w.question)
	}
	if res := w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true}); !res.Handled {
		t.Fatal("repeat Enter was not swallowed")
	}
	s.Frame()
	if w.question == nil || strings.Contains(view.Session.Contents(), "got=one") {
		t.Fatalf("repeat Enter confirmed the paste: question=%v contents=%q", w.question != nil, view.Session.Contents())
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Release: true})
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter})
	if w.question != nil {
		t.Fatal("fresh Enter did not confirm the paste")
	}
	if !pumpUntil(t, s, func() bool {
		text := view.Session.Contents()
		return strings.Contains(text, "got=one") && strings.Contains(text, "got=two")
	}) {
		t.Fatalf("paste output: %q", view.Session.Contents())
	}
}

// TestRepeatEnterAfterMenuCloseDoesNotReachTerminal covers P1: after Enter
// activates a terminal menu item, held repeats do not reach the program; once
// the key is released, a fresh Enter does.
func TestRepeatEnterAfterMenuCloseDoesNotReachTerminal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	leak := filepath.Join(dir, "leak")
	script := filepath.Join(dir, "read-one.sh")
	body := "#!/bin/sh\n" +
		"stty raw -echo 2>/dev/null || true\n" +
		"printf 'READY\r\n'\n" +
		"dd bs=1 count=1 of=" + shellQuotePath(leak) + " 2>/dev/null\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", script)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatalf("script did not start: %q", view.Session.Contents())
	}
	time.Sleep(30 * time.Millisecond) // let dd reach its read
	s.Driver().SetClipboard("")
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	w.openTerminalMenu(view, b.X+cw*2, b.Y+ch/2)
	s.Frame()
	if w.termMenu == nil {
		t.Fatal("menu did not open")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter}) // activates Select All and closes the menu
	if w.termMenu != nil {
		t.Fatal("menu remained after Enter")
	}
	for range 3 {
		if res := w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true}); !res.Handled {
			t.Fatal("repeat Enter was not swallowed")
		}
	}
	time.Sleep(50 * time.Millisecond)
	if data, err := os.ReadFile(leak); err == nil && len(data) > 0 {
		t.Fatalf("repeat Enter leaked %q to the program", data)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Release: true})
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter})
	deadline := time.Now().Add(3 * time.Second)
	for {
		if data, err := os.ReadFile(leak); err == nil && string(data) == "\r" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("fresh Enter did not reach the program: %q", view.Session.Contents())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestRepeatEnterIgnoredByAboutAndRename covers the other modal dialogs:
// a repeat Enter must not activate their default action.
func TestRepeatEnterIgnoredByAboutAndRename(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "cat")
	w.openAbout()
	s.Frame()
	if w.about == nil {
		t.Fatal("About did not open")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true})
	if w.about == nil {
		t.Fatal("repeat Enter closed About")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter})
	if w.about != nil {
		t.Fatal("fresh Enter did not close About")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Release: true})

	w.beginRename(0)
	s.Frame()
	if w.renaming == nil {
		t.Fatal("rename did not open")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true})
	if w.renaming == nil {
		t.Fatal("repeat Enter committed the rename")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter})
	if w.renaming != nil {
		t.Fatal("fresh Enter did not commit the rename")
	}
}
