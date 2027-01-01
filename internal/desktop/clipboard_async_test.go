//go:build linux || darwin

package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vivaui/viva/headless"

	"vivaterm/internal/action"
	"vivaterm/internal/layout"
	"vivaterm/internal/pane"
	"vivaterm/internal/profile"
	"vivaterm/internal/store"
	"vivaterm/internal/terminal"
	"vivaterm/locales"
)

// desktopClipboardGate intercepts clipboard reads so a test can hold them
// pending and complete them after checking the UI is still responsive.
type desktopClipboardGate struct {
	mu    sync.Mutex
	calls []func(string, error)
}

func (g *desktopClipboardGate) read(done func(string, error)) {
	g.mu.Lock()
	g.calls = append(g.calls, done)
	g.mu.Unlock()
}

func (g *desktopClipboardGate) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.calls)
}

func (g *desktopClipboardGate) wait(t *testing.T, s *headless.Session, want int) {
	t.Helper()
	if !pumpUntil(t, s, func() bool { return g.count() >= want }) {
		t.Fatalf("clipboard reads started = %d, want %d", g.count(), want)
	}
}

func (g *desktopClipboardGate) complete(t *testing.T, text string, err error) {
	t.Helper()
	g.mu.Lock()
	if len(g.calls) == 0 {
		g.mu.Unlock()
		t.Fatal("no pending clipboard read")
	}
	done := g.calls[0]
	g.calls = g.calls[1:]
	g.mu.Unlock()
	done(text, err)
}

func (w *Window) pendingPasteCount() int {
	w.pasteMu.Lock()
	defer w.pasteMu.Unlock()
	return len(w.pastePending)
}

func (w *Window) hasPendingPaste(s *terminal.Session) bool {
	w.pasteMu.Lock()
	defer w.pasteMu.Unlock()
	_, ok := w.pastePending[s]
	return ok
}

func (w *Window) setClipboardCache(known, hasText bool) {
	w.clipboardMu.Lock()
	w.clipboardKnown, w.clipboardHasText = known, hasText
	w.clipboardMu.Unlock()
}

func TestTerminalMenuClipboardSnapshotDoesNotBlock(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)
	view := w.active()
	gate := &desktopClipboardGate{}
	w.clipboardReader = gate.read
	b := view.InnerBounds()
	ow, oh := view.CellSize()

	w.openTerminalMenu(view, b.X+ow*2, b.Y+oh/2)
	s.Frame()
	gate.wait(t, s, 1)
	if w.termMenu == nil || w.termMenu.snapshotDone {
		t.Fatalf("menu state before snapshot: %+v", w.termMenu)
	}
	if n, ok := menuNode(t, s, locales.Paste()); !ok || !n.Disabled {
		t.Fatalf("Paste while unknown snapshot: %+v ok=%v", n, ok)
	}
	// Paint and Escape still run while the read is pending.
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu != nil {
		t.Fatal("Escape did not close the menu while the read was pending")
	}
	gate.complete(t, "hello", nil)
	s.Frame()
	if known, hasText := w.clipboardCache(); !known || !hasText {
		t.Fatalf("clipboard cache = %v/%v, want known non-empty", known, hasText)
	}

	// The cached snapshot shows immediately on the next open; the async read
	// then refines it and updates Paste's disabled state.
	w.openTerminalMenu(view, b.X+ow*2, b.Y+oh/2)
	s.Frame()
	if n, ok := menuNode(t, s, locales.Paste()); !ok || n.Disabled {
		t.Fatalf("cached Paste state: %+v ok=%v", n, ok)
	}
	gate.wait(t, s, 1)
	gate.complete(t, "", nil)
	if !pumpUntil(t, s, func() bool {
		return w.termMenu != nil && w.termMenu.snapshotDone && !w.termMenu.canPaste
	}) {
		t.Fatalf("async snapshot did not update menu: %+v", w.termMenu)
	}
	s.Frame()
	if n, ok := menuNode(t, s, locales.Paste()); !ok || !n.Disabled {
		t.Fatalf("Paste after empty snapshot: %+v ok=%v", n, ok)
	}
}

func TestPasteAsyncPendingRepeatAndTabClose(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.PasteMultilineConfirm = false
	w, s := openTest(t, cfg, "/bin/sh", "-c", "echo READY; while IFS= read -r line; do echo \"got=$line\"; done")
	view := w.active()
	gate := &desktopClipboardGate{}
	w.clipboardReader = gate.read
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell did not start")
	}

	// Two triggers while the first read is pending: the newest read wins and
	// the stale one never pastes.
	for range 2 {
		if err := s.Keys("ctrl+shift+v"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
	}
	gate.wait(t, s, 2)
	gate.complete(t, "stale\n", nil)
	s.Frame()
	if strings.Contains(view.Session.Contents(), "got=stale") {
		t.Fatalf("stale paste reached the terminal: %q", view.Session.Contents())
	}
	gate.complete(t, "fresh\n", nil)
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=fresh") }) {
		t.Fatalf("fresh paste missing: %q", view.Session.Contents())
	}
	if strings.Contains(view.Session.Contents(), "got=stale") {
		t.Fatalf("superseded paste reached the terminal: %q", view.Session.Contents())
	}

	// Closing the tab drops its pending paste so a late result cannot touch a
	// closed session.
	if err := w.openTab(w.defaultProfile); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	closedView := w.active()
	if err := s.Keys("ctrl+shift+v"); err != nil {
		t.Fatal(err)
	}
	gate.wait(t, s, 1)
	w.closeTab(w.tabs.Active)
	s.Frame()
	gate.complete(t, "late\n", nil)
	s.Frame()
	other := w.active()
	if other == nil || other == closedView {
		t.Fatal("closing the active tab did not select the other tab")
	}
	if strings.Contains(other.Session.Contents(), "got=late") {
		t.Fatalf("late paste reached another tab: %q", other.Session.Contents())
	}
	if _, ok := w.pastePending[closedView.Session]; ok {
		t.Fatal("closed tab kept a pending paste")
	}

	// Closing the window drops the remaining pending paste as well.
	if err := s.Keys("ctrl+shift+v"); err != nil {
		t.Fatal(err)
	}
	gate.wait(t, s, 1)
	if len(w.pastePending) != 1 {
		t.Fatalf("pending pastes before window close = %d, want 1", len(w.pastePending))
	}
	w.Close()
	if len(w.pastePending) != 0 {
		t.Fatalf("window close left %d pending paste(s)", len(w.pastePending))
	}
	gate.complete(t, "late\n", nil)
}

func TestPrimaryClipboardPolicyDesktop(t *testing.T) {
	const primaryQuery = "\033]52;p;?\033\\"
	const primaryDenied = "\x1b]52;p;\x1b\\"
	for _, mode := range []string{"allow", "ask", "deny"} {
		t.Run("read "+mode, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			cfg := store.Default()
			cfg.Language = "en"
			cfg.ClipboardRead = mode
			cfg.ConfirmClose = store.ConfirmNever
			script, file := clipboardScript(t, primaryQuery, len(primaryDenied))
			w, s := openTest(t, cfg, "/bin/sh", script)
			s.Driver().SetClipboard("keep")
			view := w.active()
			if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "DONE") }) {
				t.Fatalf("primary read did not finish: %q", view.Session.Contents())
			}
			waitReplyFile(t, file, primaryDenied)
			if w.question != nil {
				t.Fatalf("primary read opened a prompt under %s", mode)
			}
			if got := s.Driver().Clipboard(); got != "keep" {
				t.Fatalf("primary read changed clipboard to %q", got)
			}
		})
	}

	t.Run("write", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		dir := t.TempDir()
		script := filepath.Join(dir, "primary.sh")
		body := "#!/bin/sh\n" +
			"sleep 0.15\n" +
			"stty raw -echo 2>/dev/null || true\n" +
			"printf '\033]52;p;aGVsbG8=\033\\\\'\n" +
			"printf 'PRIMARY\r\n'\n" +
			"sleep 0.15\n" +
			"printf '\033]52;c;d29ybGQ=\033\\\\'\n" +
			"printf 'DONE\r\n'\n"
		if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ClipboardWrite = "allow"
		cfg.ConfirmClose = store.ConfirmNever
		w, s := openTest(t, cfg, "/bin/sh", script)
		s.Driver().SetClipboard("keep")
		view := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "PRIMARY") }) {
			t.Fatalf("primary write did not run: %q", view.Session.Contents())
		}
		if got := s.Driver().Clipboard(); got != "keep" {
			t.Fatalf("primary write overwrote the clipboard with %q", got)
		}
		if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "DONE") }) {
			t.Fatalf("ordinary write did not finish: %q", view.Session.Contents())
		}
		if got := s.Driver().Clipboard(); got != "world" {
			t.Fatalf("ordinary write clipboard = %q, want world", got)
		}
	})
}

func TestPasteAsyncReadErrorShowsNothing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "echo READY; while IFS= read -r line; do echo \"got=$line\"; done")
	view := w.active()
	gate := &desktopClipboardGate{}
	w.clipboardReader = gate.read
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell did not start")
	}
	if err := s.Keys("ctrl+shift+v"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	gate.wait(t, s, 1)
	gate.complete(t, "", errors.New("clipboard unavailable"))
	s.Frame()
	if strings.Contains(view.Session.Contents(), "got=") {
		t.Fatalf("failed paste wrote text: %q", view.Session.Contents())
	}
}

func TestTerminalMenuSnapshotKeepsSelection(t *testing.T) {
	for _, afterSnapshot := range []bool{false, true} {
		name := "before snapshot"
		if afterSnapshot {
			name = "after snapshot"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			cfg := store.Default()
			cfg.Language = "en"
			cfg.RightClick = "menu"
			cfg.ConfirmClose = store.ConfirmNever
			w, s := openTest(t, cfg, "/bin/sh", "-c", "echo marker; cat")
			view := w.active()
			if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "marker") }) {
				t.Fatal("shell did not start")
			}
			gate := &desktopClipboardGate{}
			w.clipboardReader = gate.read
			w.clipboardKnown, w.clipboardHasText = false, false
			b := view.InnerBounds()
			ow, oh := view.CellSize()
			w.openTerminalMenu(view, b.X+ow*2, b.Y+oh/2)
			s.Frame()
			if w.termMenu == nil {
				t.Fatal("menu did not open")
			}
			selectedLabel := func() string {
				items := w.terminalMenuItems(w.termMenu)
				if w.termMenu.selected < 0 || w.termMenu.selected >= len(items) {
					t.Fatalf("selected %d out of range", w.termMenu.selected)
				}
				return items[w.termMenu.selected].label
			}
			before := selectedLabel()
			if before != locales.SelectAll() {
				t.Fatalf("initial selection = %q, want Select All", before)
			}
			gate.wait(t, s, 1)
			if afterSnapshot {
				gate.complete(t, "pasted-text\n", nil)
				if !pumpUntil(t, s, func() bool {
					return w.termMenu != nil && w.termMenu.snapshotDone
				}) {
					t.Fatal("snapshot did not arrive")
				}
				s.Frame()
				if got := selectedLabel(); got != before {
					t.Fatalf("selection jumped from %q to %q after snapshot", before, got)
				}
			} else if w.termMenu.snapshotDone {
				t.Fatal("snapshot arrived before the pre-snapshot Enter")
			}
			if err := s.Keys("enter"); err != nil {
				t.Fatal(err)
			}
			s.Frame()
			if w.termMenu != nil {
				t.Fatal("Enter did not close the menu")
			}
			if got := view.SelectionText(); !strings.Contains(got, "marker") {
				t.Fatalf("Enter on %q selected %q, want Select All selection", before, got)
			}
			if strings.Contains(view.Session.Contents(), "pasted-text") {
				t.Fatalf("Enter activated Paste instead of Select All: %q", view.Session.Contents())
			}
			if !afterSnapshot {
				gate.complete(t, "pasted-text\n", nil)
				s.Frame()
			}
		})
	}
}

func TestPastePendingCancelledByContextSwitch(t *testing.T) {
	scriptArgs := "echo READY; while IFS= read -r line; do echo \"got=$line\"; done"

	t.Run("tab switch", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ConfirmClose = store.ConfirmNever
		cfg.PasteMultilineConfirm = true
		w, s := openTest(t, cfg, "/bin/sh", "-c", scriptArgs)
		first := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(first.Session.Contents(), "READY") }) {
			t.Fatal("first shell did not start")
		}
		if err := w.openTab(w.defaultProfile); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		second := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(second.Session.Contents(), "READY") }) {
			t.Fatal("second shell did not start")
		}
		w.activateTab(0)
		s.Frame()
		first = w.active()
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		if err := s.Keys("ctrl+shift+v"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		gate.wait(t, s, 1)
		w.activateTab(1)
		s.Frame()
		gate.complete(t, "one\ntwo\n", nil)
		for range 3 {
			s.Frame()
		}
		if w.question != nil {
			t.Fatalf("tab switch opened paste confirmation on the new tab: %+v", w.question)
		}
		if strings.Contains(first.Session.Contents(), "got=one") || strings.Contains(second.Session.Contents(), "got=one") {
			t.Fatalf("switched tab paste wrote text: first=%q second=%q", first.Session.Contents(), second.Session.Contents())
		}
		if got := w.pendingPasteCount(); got != 0 {
			t.Fatalf("tab switch left %d pending paste(s)", got)
		}
	})

	t.Run("focus pane", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ConfirmClose = store.ConfirmNever
		cfg.PasteMultilineConfirm = true
		cfg.MaxPanes = 4
		w, s := openTest(t, cfg, "/bin/sh", "-c", scriptArgs)
		left := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(left.Session.Contents(), "READY") }) {
			t.Fatal("left pane did not start")
		}
		if err := w.split(layout.SideBySide); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		right := w.active()
		if right == nil || right == left {
			t.Fatal("split did not focus a new pane")
		}
		if !pumpUntil(t, s, func() bool {
			return strings.Contains(right.Session.Contents(), "READY") && strings.Contains(left.Session.Contents(), "READY")
		}) {
			t.Fatal("split panes did not start")
		}
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		if err := s.Keys("ctrl+shift+v"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		gate.wait(t, s, 1)
		tab, _ := w.tabs.Front()
		w.movePaneFocus(tab, pane.Left)
		s.Frame()
		if w.active() != left {
			t.Fatal("focus did not move to the left pane")
		}
		gate.complete(t, "one\ntwo\n", nil)
		for range 3 {
			s.Frame()
		}
		if w.question != nil {
			t.Fatalf("focus switch opened paste confirmation: %+v", w.question)
		}
		if strings.Contains(left.Session.Contents(), "got=one") || strings.Contains(right.Session.Contents(), "got=one") {
			t.Fatalf("focus switch paste wrote text: left=%q right=%q", left.Session.Contents(), right.Session.Contents())
		}
		if got := w.pendingPasteCount(); got != 0 {
			t.Fatalf("focus switch left %d pending paste(s)", got)
		}
	})

	t.Run("close pane", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ConfirmClose = store.ConfirmNever
		cfg.PasteMultilineConfirm = true
		cfg.MaxPanes = 4
		w, s := openTest(t, cfg, "/bin/sh", "-c", scriptArgs)
		left := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(left.Session.Contents(), "READY") }) {
			t.Fatal("left pane did not start")
		}
		if err := w.split(layout.SideBySide); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		if !pumpUntil(t, s, func() bool {
			return strings.Contains(left.Session.Contents(), "READY") && w.active() != nil &&
				strings.Contains(w.active().Session.Contents(), "READY")
		}) {
			t.Fatal("split panes did not start")
		}
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		if err := s.Keys("ctrl+shift+v"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		gate.wait(t, s, 1)
		if !w.dispatch(action.PaneClose, false) {
			t.Fatal("PaneClose did not dispatch")
		}
		if got := w.pendingPasteCount(); got != 0 {
			t.Fatalf("PaneClose left %d pending paste(s) before the next frame", got)
		}
		s.Frame()
		gate.complete(t, "one\ntwo\n", nil)
		for range 3 {
			s.Frame()
		}
		if w.question != nil {
			t.Fatalf("pane close opened paste confirmation: %+v", w.question)
		}
		if strings.Contains(left.Session.Contents(), "got=one") {
			t.Fatalf("pane close paste wrote to remaining pane: %q", left.Session.Contents())
		}
	})
}

func TestReadClipboardAsyncDeliveryUnboundAndCacheSequence(t *testing.T) {
	t.Run("delivery unbound", func(t *testing.T) {
		w := &Window{}
		w.clipboardReader = func(cb func(string, error)) { cb("x", nil) }
		called := false
		dropped := make(chan struct{})
		w.readClipboardAsyncDrop(func(string, error) { called = true }, func() { close(dropped) })
		select {
		case <-dropped:
		case <-time.After(2 * time.Second):
			t.Fatal("dropped callback did not run when Delivery.Post refused")
		}
		if called {
			t.Fatal("done ran although the result could not be delivered")
		}
		s := &terminal.Session{}
		token := w.beginPaste(s)
		done := make(chan struct{})
		w.readClipboardAsyncDrop(func(string, error) {}, func() {
			w.dropPaste(s, token)
			close(done)
		})
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("dropped paste cleanup did not run")
		}
		w.pasteMu.Lock()
		pending := len(w.pastePending)
		w.pasteMu.Unlock()
		if pending != 0 {
			t.Fatalf("unbound delivery left %d pending paste(s)", pending)
		}
	})

	t.Run("monotonic cache", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ConfirmClose = store.ConfirmNever
		w, s := openTest(t, cfg)
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		done := make(chan struct{})
		w.readClipboardAsync(func(string, error) { close(done) })
		gate.wait(t, s, 1)
		if err := w.setClipboardText("new"); err != nil {
			t.Fatal(err)
		}
		gate.complete(t, "", nil)
		if !pumpUntil(t, s, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		}) {
			t.Fatal("older read did not finish")
		}
		if known, hasText := w.clipboardCache(); !known || !hasText {
			t.Fatalf("older read overwrote newer clipboard cache: known=%v hasText=%v", known, hasText)
		}
	})
}

func TestPastePendingMoreContexts(t *testing.T) {
	scriptArgs := "echo READY; while IFS= read -r line; do echo \"got=$line\"; done"

	t.Run("new tab", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ConfirmClose = store.ConfirmNever
		cfg.PasteMultilineConfirm = true
		w, s := openTest(t, cfg, "/bin/sh", "-c", scriptArgs)
		old := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(old.Session.Contents(), "READY") }) {
			t.Fatal("shell did not start")
		}
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		if err := s.Keys("ctrl+shift+v"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		gate.wait(t, s, 1)
		if err := w.openTab(w.defaultProfile); err != nil {
			t.Fatal(err)
		}
		if got := w.pendingPasteCount(); got != 0 {
			t.Fatalf("openTab left %d pending paste(s)", got)
		}
		s.Frame()
		fresh := w.active()
		if fresh == nil || fresh == old {
			t.Fatal("new tab did not become active")
		}
		gate.complete(t, "one\ntwo\n", nil)
		for range 3 {
			s.Frame()
		}
		if w.question != nil {
			t.Fatalf("new tab opened paste confirmation: %+v", w.question)
		}
		if strings.Contains(old.Session.Contents(), "got=one") || strings.Contains(fresh.Session.Contents(), "got=one") {
			t.Fatalf("new tab paste wrote text: old=%q fresh=%q", old.Session.Contents(), fresh.Session.Contents())
		}
	})

	t.Run("duplicate tab", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ConfirmClose = store.ConfirmNever
		cfg.PasteMultilineConfirm = true
		w, s := openTest(t, cfg, "/bin/sh", "-c", scriptArgs)
		old := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(old.Session.Contents(), "READY") }) {
			t.Fatal("shell did not start")
		}
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		if err := s.Keys("ctrl+shift+v"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		gate.wait(t, s, 1)
		w.duplicateTab(0)
		if got := w.pendingPasteCount(); got != 0 {
			t.Fatalf("duplicateTab left %d pending paste(s)", got)
		}
		s.Frame()
		fresh := w.active()
		if fresh == nil || fresh == old {
			t.Fatal("duplicated tab did not become active")
		}
		gate.complete(t, "one\ntwo\n", nil)
		for range 3 {
			s.Frame()
		}
		if w.question != nil {
			t.Fatalf("duplicate tab opened paste confirmation: %+v", w.question)
		}
		if strings.Contains(old.Session.Contents(), "got=one") || strings.Contains(fresh.Session.Contents(), "got=one") {
			t.Fatalf("duplicate tab paste wrote text: old=%q fresh=%q", old.Session.Contents(), fresh.Session.Contents())
		}
	})

	t.Run("split", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ConfirmClose = store.ConfirmNever
		cfg.PasteMultilineConfirm = true
		cfg.MaxPanes = 4
		w, s := openTest(t, cfg, "/bin/sh", "-c", scriptArgs)
		old := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(old.Session.Contents(), "READY") }) {
			t.Fatal("shell did not start")
		}
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		if err := s.Keys("ctrl+shift+v"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		gate.wait(t, s, 1)
		if err := w.split(layout.SideBySide); err != nil {
			t.Fatal(err)
		}
		if got := w.pendingPasteCount(); got != 0 {
			t.Fatalf("split left %d pending paste(s)", got)
		}
		s.Frame()
		fresh := w.active()
		if fresh == nil || fresh == old {
			t.Fatal("split did not focus the new pane")
		}
		gate.complete(t, "one\ntwo\n", nil)
		for range 3 {
			s.Frame()
		}
		if w.question != nil {
			t.Fatalf("split opened paste confirmation: %+v", w.question)
		}
		if strings.Contains(old.Session.Contents(), "got=one") || strings.Contains(fresh.Session.Contents(), "got=one") {
			t.Fatalf("split paste wrote text: old=%q fresh=%q", old.Session.Contents(), fresh.Session.Contents())
		}
	})

	t.Run("moveTab background active", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ConfirmClose = store.ConfirmNever
		cfg.PasteMultilineConfirm = true
		w, s := openTest(t, cfg, "/bin/sh", "-c", scriptArgs)
		first := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(first.Session.Contents(), "READY") }) {
			t.Fatal("first shell did not start")
		}
		if err := w.openTab(w.defaultProfile); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		secondView := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(secondView.Session.Contents(), "READY") }) {
			t.Fatal("second shell did not start")
		}
		w.activateTab(0)
		s.Frame()
		first = w.active()
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		if err := s.Keys("ctrl+shift+v"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		gate.wait(t, s, 1)
		w.moveTab(1, 0)
		s.Frame()
		if w.tabs.Active != 0 || w.active() != secondView {
			t.Fatalf("moveTab did not bring the moved background tab active: active=%d view match=%v", w.tabs.Active, w.active() == secondView)
		}
		if got := w.pendingPasteCount(); got != 0 {
			t.Fatalf("moveTab left %d pending paste(s)", got)
		}
		gate.complete(t, "one\ntwo\n", nil)
		for range 3 {
			s.Frame()
		}
		if w.question != nil {
			t.Fatalf("moveTab opened paste confirmation: %+v", w.question)
		}
		if strings.Contains(first.Session.Contents(), "got=one") || strings.Contains(secondView.Session.Contents(), "got=one") {
			t.Fatalf("moveTab paste wrote text: first=%q second=%q", first.Session.Contents(), secondView.Session.Contents())
		}
	})

	t.Run("close inactive tab keeps pending", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ConfirmClose = store.ConfirmNever
		cfg.PasteMultilineConfirm = false
		w, s := openTest(t, cfg, "/bin/sh", "-c", scriptArgs)
		active := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(active.Session.Contents(), "READY") }) {
			t.Fatal("first shell did not start")
		}
		if err := w.openTab(w.defaultProfile); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		second := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(second.Session.Contents(), "READY") }) {
			t.Fatal("second shell did not start")
		}
		w.activateTab(0)
		s.Frame()
		active = w.active()
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		if err := s.Keys("ctrl+shift+v"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		gate.wait(t, s, 1)
		w.closeTab(1)
		if got := w.pendingPasteCount(); got != 1 {
			t.Fatalf("closing inactive tab left %d pending paste(s), want 1", got)
		}
		s.Frame()
		gate.complete(t, "ok\n", nil)
		if !pumpUntil(t, s, func() bool { return strings.Contains(active.Session.Contents(), "got=ok") }) {
			t.Fatalf("active paste after closing background tab missing: %q", active.Session.Contents())
		}
	})
}

func TestPaneCloseCancelsClipboardPrompt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	script := filepath.Join(dir, "query.sh")
	body := "#!/bin/sh\n" +
		"stty raw -echo 2>/dev/null || true\n" +
		"printf '\033]52;c;?\033\\'\n" +
		"printf 'READY\r\n'\n" +
		"cat\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ClipboardRead = "ask"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.MaxPanes = 4
	w, s := openTest(t, cfg, "/bin/sh", "-c", "cat")
	s.Driver().SetClipboard("hello")
	w.defaultProfile = profile.Profile{ID: "query", Name: "Query", Command: "/bin/sh", Args: []string{script}}
	if err := w.split(layout.SideBySide); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	queryView := w.active()
	if queryView == nil {
		t.Fatal("split pane missing")
	}
	if !pumpUntil(t, s, func() bool {
		return w.question != nil && w.questionClipboard == queryView.Session
	}) {
		t.Fatalf("clipboard prompt did not open for closing pane; contents=%q", queryView.Session.Contents())
	}
	if !w.dispatch(action.PaneClose, false) {
		t.Fatal("PaneClose did not dispatch")
	}
	if w.question != nil {
		t.Fatalf("PaneClose left clipboard prompt: %+v", w.question)
	}
	if n := queryView.Session.PendingClipboardCount(); n != 0 {
		t.Fatalf("PaneClose left %d pending clipboard read(s)", n)
	}
	s.Frame()
	if w.question != nil {
		t.Fatalf("clipboard prompt returned after PaneClose: %+v", w.question)
	}
}

func TestClipboardDeliveryPostFailureAbandonsReads(t *testing.T) {
	t.Run("delivery closed", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		dir := t.TempDir()
		script := filepath.Join(dir, "query.sh")
		body := "#!/bin/sh\n" +
			"stty raw -echo 2>/dev/null || true\n" +
			"printf '\033]52;c;?\033\\'\n" +
			"printf 'READY\r\n'\n" +
			"sleep 5\n"
		if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ClipboardRead = "allow"
		cfg.ConfirmClose = store.ConfirmNever
		w, err := Open(cfg, []string{"/bin/sh", script})
		if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
			t.Skip(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		sess, err := headless.Open(w.Config(), nil, headless.Options{Scale: 1})
		if err != nil {
			w.Close()
			t.Fatal(err)
		}
		closed := false
		defer func() {
			if !closed {
				sess.Close()
				w.Close()
			}
		}()
		if err := sess.Frame(); err != nil {
			t.Fatal(err)
		}
		view := w.active()
		pumpUntil(t, sess, func() bool { return gate.count() >= 1 })
		if gate.count() < 1 {
			t.Fatalf("terminal clipboard read did not start; contents=%q", view.Session.Contents())
		}
		session := view.Session
		// Viva closes the Delivery when the window loop ends; the deferred
		// session close happens later. Complete the read after Delivery is
		// gone so Post returns false and the worker must not call done.
		sess.Close()
		gate.complete(t, "late", nil)
		if n := session.PendingClipboardCount(); n != 0 {
			t.Fatalf("failed Delivery.Post left %d pending clipboard read(s)", n)
		}
		w.Close()
		closed = true
	})

	t.Run("program exit drops clipboard", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		dir := t.TempDir()
		script := filepath.Join(dir, "query.sh")
		body := "#!/bin/sh\n" +
			"stty raw -echo 2>/dev/null || true\n" +
			"printf '\033]52;c;?\033\\'\n" +
			"printf 'READY\r\n'\n" +
			"sleep 0.5\n"
		if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		cfg := store.Default()
		cfg.Language = "en"
		cfg.ClipboardRead = "allow"
		cfg.ConfirmClose = store.ConfirmNever
		w, err := Open(cfg, []string{"/bin/sh", script})
		if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
			t.Skip(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		gate := &desktopClipboardGate{}
		w.clipboardReader = gate.read
		sess, err := headless.Open(w.Config(), nil, headless.Options{Scale: 1})
		if err != nil {
			w.Close()
			t.Fatal(err)
		}
		closed := false
		defer func() {
			if !closed {
				sess.Close()
				w.Close()
			}
		}()
		if err := sess.Frame(); err != nil {
			t.Fatal(err)
		}
		view := w.active()
		gate.wait(t, sess, 1)
		if !pumpUntil(t, sess, func() bool { return view.Session.Ended() }) {
			t.Fatal("program did not exit")
		}
		if n := view.Session.PendingClipboardCount(); n != 0 {
			t.Fatalf("program exit left %d pending clipboard read(s)", n)
		}
		// The late read result still reaches the owner thread through an open
		// window, but the closed clipboard queue must ignore it safely.
		gate.complete(t, "late", nil)
		if err := sess.Frame(); err != nil {
			t.Fatal(err)
		}
		if n := view.Session.PendingClipboardCount(); n != 0 {
			t.Fatalf("late callback left %d pending clipboard read(s)", n)
		}
	})

}
