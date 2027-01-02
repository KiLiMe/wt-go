//go:build linux || darwin

package desktop

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/action"
	"vivaterm/internal/layout"
	"vivaterm/internal/pane"
	"vivaterm/internal/profile"
	"vivaterm/internal/store"
)

func terminalZoomModifier() gfx.Modifiers {
	if runtime.GOOS == "darwin" {
		return gfx.ModifierMeta
	}
	return gfx.ModifierControl
}

func TestTerminalFontZoomShortcuts(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.Font.Size = 16
	w, _ := openTest(t, cfg, "/bin/sh", "-c", "cat")
	view := w.active()
	if view == nil {
		t.Fatal("no active terminal view")
	}
	zoom := terminalZoomModifier()
	press := func(text string, mods gfx.Modifiers) {
		t.Helper()
		if res := w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: text, Modifiers: mods}); !res.Handled {
			t.Fatalf("zoom key %q with %v was not handled", text, mods)
		}
	}
	press("=", zoom)
	if got := view.EffectiveFontSize(); got != 17 {
		t.Fatalf("zoom in = %v, want 17", got)
	}
	press("=", zoom|gfx.ModifierShift)
	if got := view.EffectiveFontSize(); got != 18 {
		t.Fatalf("zoom in with plus = %v, want 18", got)
	}
	press("-", zoom)
	if got := view.EffectiveFontSize(); got != 17 {
		t.Fatalf("zoom out = %v, want 17", got)
	}
	press("0", zoom)
	if got := view.EffectiveFontSize(); got != 16 {
		t.Fatalf("zoom reset = %v, want 16", got)
	}
	if w.settings.Font.Size != 16 {
		t.Fatalf("local zoom changed settings font size to %v", w.settings.Font.Size)
	}

	press("=", zoom) // zoom the first terminal again before opening another
	if err := w.openTabIn(profile.Profile{Name: "Second", Command: "/bin/sh", Args: []string{"-c", "cat"}}, ""); err != nil {
		t.Fatal(err)
	}
	second := w.active()
	if second == nil || second == view {
		t.Fatal("second terminal did not open")
	}
	if got := second.EffectiveFontSize(); got != 16 {
		t.Fatalf("new tab inherited local zoom: %v", got)
	}
	if got := view.EffectiveFontSize(); got != 17 {
		t.Fatalf("first tab lost its local zoom: %v", got)
	}
}

func TestTerminalWheelZoomAndManagerBaseSize(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.Font.Size = 16
	cfg.ScrollMultiplier = 2
	script := "i=0; while [ $i -lt 100 ]; do printf 'line %03d\\r\\n' \"$i\"; i=$((i+1)); done; printf 'END\\r\\n'; cat"
	w, s := openTest(t, cfg, "/bin/sh", "-c", script)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "END") }) {
		t.Fatalf("scrollback output missing: %q", view.Session.Contents())
	}
	if view.ScrollMultiplier != 2 {
		t.Fatalf("view scroll multiplier = %v, want 2", view.ScrollMultiplier)
	}
	offset := func() int { return int(view.Session.Scrollbar().Offset) }
	bottom := offset()
	tab, ok := w.tabs.Front()
	if !ok || tab.Focus == nil {
		t.Fatal("no focused terminal pane")
	}
	res := w.scroll(gfx.ScrollEvent{X: 100, Y: stripHeight + 10, Target: terminalID(tab.Focus.ID), DeltaY: -48})
	if !res.Handled {
		t.Fatal("terminal wheel scroll was not handled")
	}
	if got := offset(); got != bottom-6 {
		t.Fatalf("one notch with scrollMultiplier 2 = %d, want %d (multiplier applied once)", got, bottom-6)
	}

	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	cellW0, cellH0 := view.CellSize()
	if input := view.Text(app.TextInputContext{Terminal: true}); input == nil || input.FontSize != 16 {
		t.Fatalf("baseline preedit font = %+v, want 16", input)
	}
	before := offset()
	zoomMods := terminalZoomModifier()
	view.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: -48, Modifiers: zoomMods})
	if got := view.EffectiveFontSize(); got != 17 {
		t.Fatalf("wheel zoom = %v, want 17", got)
	}
	if offset() != before {
		t.Fatalf("wheel zoom scrolled the terminal: offset %d, want %d", offset(), before)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	cellW1, cellH1 := view.CellSize()
	if cellH1 <= cellH0 || cellW1 < cellW0 {
		t.Fatalf("zoomed layout cells = %vx%v, want larger than %vx%v", cellW1, cellH1, cellW0, cellH0)
	}
	if input := view.Text(app.TextInputContext{Terminal: true}); input == nil || input.FontSize != 17 {
		t.Fatalf("zoomed preedit font = %+v, want 17", input)
	}

	w.settings.Font.Size = 20
	w.apply(w.settings)
	if got := view.EffectiveFontSize(); got != 20 {
		t.Fatalf("global font change left local zoom at %v, want 20", got)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if input := view.Text(app.TextInputContext{Terminal: true}); input == nil || input.FontSize != 20 {
		t.Fatalf("new base preedit font = %+v, want 20", input)
	}
	if w.settings.Font.Size != 20 || view.ScrollMultiplier != 2 {
		t.Fatalf("settings after apply = font %v scroll %v", w.settings.Font.Size, view.ScrollMultiplier)
	}
}

func TestTerminalFontZoomIsolatedFromTextContexts(t *testing.T) {
	zoom := terminalZoomModifier()
	cases := []struct {
		name string
		open func(*Window)
	}{
		{"find", func(w *Window) { w.openFind() }},
		{"rename", func(w *Window) { w.beginRename(0) }},
		{"palette", func(w *Window) { w.openPalette() }},
		{"settings", func(w *Window) { w.preferences() }},
		{"modal question", func(w *Window) {
			w.ask(question{title: "Title", body: "Body", yes: "OK", accept: func() {}})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			cfg := store.Default()
			cfg.Language = "en"
			cfg.ConfirmClose = store.ConfirmNever
			cfg.Font.Size = 16
			w, _ := openTest(t, cfg, "/bin/sh", "-c", "cat")
			view := w.active()
			if view == nil {
				t.Fatal("no active terminal view")
			}
			tc.open(w)
			w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "=", Modifiers: zoom})
			if got := view.EffectiveFontSize(); got != 16 {
				t.Fatalf("zoom key leaked into terminal from %s context: font %v", tc.name, got)
			}
		})
	}
}

func TestTerminalPaneCloseOthersKeepsHeldKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	logPath := filepath.Join(t.TempDir(), "keys.bin")
	w, _, view := openKeyLogTerminal(t, cfg, logPath)
	tab, ok := w.tabs.Front()
	if !ok || tab.Focus == nil {
		t.Fatal("no focused terminal tab")
	}
	origID := tab.Focus.ID
	// split reuses defaultProfile; give the new pane a plain shell so it does
	// not rerun the key-log script and truncate the original pane's log.
	w.defaultProfile = profile.Profile{Name: "other", Command: "/bin/sh", Args: []string{"-c", "cat"}}
	if err := w.split(layout.SideBySide); err != nil {
		t.Fatal(err)
	}
	var orig *pane.Node
	for _, n := range tab.Panes() {
		if n.ID == origID {
			orig = n
			break
		}
	}
	if orig == nil {
		t.Fatalf("original pane ID %d disappeared after split", origID)
	}
	w.focusPane(tab, orig)
	if w.active() != view {
		t.Fatal("refocusing the original pane failed")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Typed: "c"})
	waitKeyLogContains(t, logPath, "c")
	w.dispatch(action.PaneCloseOthers, false)
	if tab.Focus != orig || w.active() != view {
		t.Fatal("closing other panes changed the focused terminal")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Release: true})
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "x", Typed: "x"})
	waitKeyLogEquals(t, logPath, "c\x1b[99;1:3ux")
}
