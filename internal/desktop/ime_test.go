//go:build linux || darwin

package desktop

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/layout"
	"vivaterm/internal/store"
)

func clickTerminalForIME(t *testing.T, s *headless.Session) {
	t.Helper()
	if err := s.Click(80, 120); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
}

func TestFontCatalogUpdateKeepsPreeditAndFace(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	src := newFontSource(func() (fontCatalog, error) {
		close(started)
		<-release
		return fontCatalog{
			installed: []string{"Hack", "Noto Mono"},
			mono:      []string{"Hack", "Noto Mono"},
		}, nil
	})
	cfg := store.Default()
	cfg.Font.Family = "Hack, Noto Mono"
	cfg.Font.Weight = 600
	w, s := openFontTest(t, cfg, src, nil)
	<-started
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	clickTerminalForIME(t, s)
	view := w.active()
	if err := s.Compose("你好世界"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	before := s.Snapshot().Editor
	if before == nil || !before.Composing || before.Value != "你好世界" || before.MonoFace != view.Face {
		t.Fatalf("preedit before font load = %+v face=%v", before, view.Face)
	}
	if before.MonoFace != gfx.MonoSystem {
		t.Fatalf("preedit face before load = %v, want MonoSystem", before.MonoFace)
	}
	close(release)
	frameUntil(t, s, "font catalog", func() bool { return w.fontsLoaded })
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	after := s.Snapshot().Editor
	if after == nil || !after.Composing || after.Value != "你好世界" {
		t.Fatalf("preedit lost after font load: %+v", after)
	}
	if after.MonoFace != view.Face || after.Weight != 600 || after.FontSize != view.EffectiveFontSize() {
		t.Fatalf("preedit face/metric not updated: %+v view face=%v size=%v", after, view.Face, view.EffectiveFontSize())
	}
	ib := view.InnerBounds()
	if after.Bounds.Width <= 0 || after.Bounds.X < ib.X-0.01 || after.Bounds.Y < ib.Y-0.01 ||
		after.Bounds.X+after.Bounds.Width > ib.X+ib.Width+0.01 || after.Bounds.Y+after.Bounds.Height > ib.Y+ib.Height+0.01 {
		t.Fatalf("preedit bounds %+v outside inner grid %+v", after.Bounds, ib)
	}
}

func TestPreeditClearedOnTabAndPaneSwitch(t *testing.T) {
	cfg := store.Default()
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	clickTerminalForIME(t, s)
	view := w.active()
	if err := s.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if ed := s.Snapshot().Editor; ed == nil || !ed.Composing {
		t.Fatalf("preedit before switch = %+v", ed)
	}
	w.preferences()
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if st := view.Text(app.TextInputContext{Terminal: true}); st == nil || st.State.Composing {
		t.Fatalf("old tab kept preedit after settings switch: %+v", st)
	}
	terminalTab := 0
	for i, tab := range w.tabs.Tabs {
		if tab != w.settingsTab {
			terminalTab = i
			break
		}
	}
	w.activateTab(terminalTab)
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	clickTerminalForIME(t, s)
	if ed := s.Snapshot().Editor; ed == nil || ed.Composing || ed.Value != "" {
		t.Fatalf("preedit resurrected after tab switch: %+v", ed)
	}
	if err := s.Compose("hao"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	oldPane := w.active()
	if err := w.split(layout.Stacked); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if st := oldPane.Text(app.TextInputContext{Terminal: true}); st == nil || st.State.Composing {
		t.Fatalf("old pane kept preedit after split: %+v", st)
	}
	next := w.active()
	if next == nil || next == oldPane {
		t.Fatal("split did not move focus to a new pane")
	}
	if ed := s.Snapshot().Editor; ed == nil || ed.Composing || ed.Value != "" {
		t.Fatalf("preedit survived split: %+v", ed)
	}
	if err := s.Compose("世界"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	ed := s.Snapshot().Editor
	if ed == nil || !ed.Composing || ed.Value != "世界" {
		t.Fatalf("new pane preedit = %+v", ed)
	}
	ib := next.InnerBounds()
	if ed.Bounds.X < ib.X-0.01 || ed.Bounds.X+ed.Bounds.Width > ib.X+ib.Width+0.01 ||
		ed.Bounds.Y < ib.Y-0.01 || ed.Bounds.Y+ed.Bounds.Height > ib.Y+ib.Height+0.01 {
		t.Fatalf("new pane preedit bounds %+v outside inner %+v", ed.Bounds, ib)
	}
}

func TestTerminalTextEndedSessionIsNil(t *testing.T) {
	cfg := store.Default()
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf READY; exit")
	view := w.active()
	pumpUntil(t, s, func() bool { return view != nil && view.Session.Ended() })
	if view.Text(app.TextInputContext{Terminal: true}) != nil {
		t.Fatal("ended terminal still returned a text input")
	}
}

func TestPreeditClearedByFindAndNonTerminalClick(t *testing.T) {
	cfg := store.Default()
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	clickTerminalForIME(t, s)
	view := w.active()
	if err := s.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if st := view.Text(app.TextInputContext{Terminal: true}); st == nil || !st.State.Composing {
		t.Fatalf("preedit before find = %+v", st)
	}
	w.openFind()
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if st := view.Text(app.TextInputContext{Terminal: true}); st == nil || st.State.Composing {
		t.Fatalf("terminal preedit survived openFind: %+v", st)
	}
	if ed := s.Snapshot().Editor; ed != nil && ed.Composing {
		t.Fatalf("editor still composing in find: %+v", ed)
	}
	w.dismiss()
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	clickTerminalForIME(t, s)
	if ed := s.Snapshot().Editor; ed == nil || ed.Composing || ed.Value != "" {
		t.Fatalf("preedit resurrected after closing find: %+v", ed)
	}
	// Composing then clicking a non-terminal control (the tab strip) clears the
	// terminal state immediately through the pointer path and paint focus check.
	if err := s.Compose("hao"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := s.Click(40, 10); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if st := view.Text(app.TextInputContext{Terminal: true}); st == nil || st.State.Composing {
		t.Fatalf("terminal preedit survived tab-strip click: %+v", st)
	}
	clickTerminalForIME(t, s)
	if ed := s.Snapshot().Editor; ed == nil || ed.Composing || ed.Value != "" {
		t.Fatalf("preedit resurrected after tab-strip click: %+v", ed)
	}
}

func TestPreeditClearedOnFocusLossAndDeactivation(t *testing.T) {
	cfg := store.Default()
	cfg.ConfirmClose = store.ConfirmNever
	for _, tc := range []struct {
		name    string
		lose    func(*headless.Session) error
		restore func(*headless.Session) error
	}{
		{"focus lost", func(s *headless.Session) error { return s.LoseFocus() },
			func(s *headless.Session) error { return s.Driver().ActivateWindow() }},
		{"deactivated", func(s *headless.Session) error { return s.Driver().DeactivateWindow() },
			func(s *headless.Session) error { return s.Driver().ActivateWindow() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, s := openTest(t, cfg)
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			clickTerminalForIME(t, s)
			view := w.active()
			if err := s.Compose("ni"); err != nil {
				t.Fatal(err)
			}
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			if st := view.Text(app.TextInputContext{Terminal: true}); st == nil || !st.State.Composing {
				t.Fatalf("preedit before %s = %+v", tc.name, st)
			}
			if err := tc.lose(s); err != nil {
				t.Fatal(err)
			}
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			if st := view.Text(app.TextInputContext{Terminal: true}); st == nil || st.State.Composing {
				t.Fatalf("terminal preedit after %s = %+v", tc.name, st)
			}
			if ed := s.Snapshot().Editor; ed != nil && (ed.Composing || ed.Value != "") {
				t.Fatalf("editor after %s = %+v", tc.name, ed)
			}
			if err := tc.restore(s); err != nil {
				t.Fatal(err)
			}
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			clickTerminalForIME(t, s)
			if ed := s.Snapshot().Editor; ed == nil || ed.Composing || ed.Value != "" {
				t.Fatalf("preedit resurrected after restoring %s: %+v", tc.name, ed)
			}
			// The terminal accepts a fresh composition after focus returns.
			if err := s.Compose("hao"); err != nil {
				t.Fatal(err)
			}
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			if ed := s.Snapshot().Editor; ed == nil || !ed.Composing || ed.Value != "hao" {
				t.Fatalf("fresh composition after %s = %+v", tc.name, ed)
			}
		})
	}
}
