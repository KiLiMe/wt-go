//go:build linux || darwin

package desktop

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/store"
	"vivaterm/locales"
)

const promptEps = 0.01

func rectIn(r, b gfx.Rect) bool {
	return r.X >= b.X-promptEps && r.Y >= b.Y-promptEps &&
		r.X+r.Width <= b.X+b.Width+promptEps && r.Y+r.Height <= b.Y+b.Height+promptEps
}

func rectOverlap(a, b gfx.Rect) bool {
	return a.Width > 0 && a.Height > 0 && b.Width > 0 && b.Height > 0 &&
		a.X < b.X+b.Width-promptEps && b.X < a.X+a.Width-promptEps &&
		a.Y < b.Y+b.Height-promptEps && b.Y < a.Y+a.Height-promptEps
}

func TestFindLayoutGeometry(t *testing.T) {
	for _, width := range []float32{900, 400, 301, 300, 299, 240, 200, 160, 152, 151, 140, 139, 100, 60, 56.875, 40, 20} {
		for _, height := range []float32{600, 120} {
			room := gfx.Rect{X: 30, Y: 40, Width: width, Height: height}
			l := layoutFind(room)
			if l.bounds.Width <= 0 || l.bounds.Height <= 0 {
				t.Fatalf("width %v height %v: empty bounds %+v", width, height, l.bounds)
			}
			if !rectIn(l.bounds, room) {
				t.Fatalf("width %v height %v: prompt %+v outside pane %+v", width, height, l.bounds, room)
			}
			active := []gfx.Rect{l.field, l.close}
			if l.showButtons {
				active = append(active, l.prev, l.next)
			}
			if l.showStatus && l.wide {
				active = append(active, l.status)
			}
			if l.showScope {
				active = append(active, l.scopeLabel, l.scopeStatus)
			}
			for i, r := range active {
				if r.Width < 0 || r.Height < 0 {
					t.Fatalf("width %v height %v: negative rect %d: %+v (layout %+v)", width, height, i, r, l)
				}
				if !rectIn(r, l.bounds) {
					t.Fatalf("width %v height %v: rect %d %+v outside prompt %+v", width, height, i, r, l.bounds)
				}
				for j := i + 1; j < len(active); j++ {
					if rectOverlap(r, active[j]) {
						t.Fatalf("width %v height %v: rect %d %+v overlaps rect %d %+v", width, height, i, r, j, active[j])
					}
				}
			}
			if l.field.Width <= 0 {
				t.Fatalf("width %v height %v: field has no width: %+v", width, height, l)
			}
			switch {
			case width >= findNarrow:
				if !l.wide || l.compact || l.showScope || !l.showButtons || l.bounds.Height != findHeight {
					t.Fatalf("width %v: not wide layout: %+v", width, l)
				}
			case width >= findCompactWidth:
				if l.wide || l.compact || !l.showScope || !l.showButtons || l.bounds.Height != findHeight+findScopeHeight {
					t.Fatalf("width %v: not narrow layout: %+v", width, l)
				}
			default:
				if l.wide || !l.compact || l.showScope || l.showButtons || l.showStatus || l.bounds.Height != findHeight {
					t.Fatalf("width %v: not compact layout: %+v", width, l)
				}
			}
		}
	}
}

func TestFindBarWideStatusDoesNotStealButtons(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'needle one\\r\\nneedle two\\r\\nplain\\r\\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "plain") }) {
		t.Fatal("output missing")
	}
	if err := s.Resize(900, 600); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("ctrl+shift+f"); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("needle"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return view.Session.SearchStatus().Selected > 0 }) {
		t.Fatalf("search not selected: %+v", view.Session.SearchStatus())
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	l := layoutFind(w.focusedPaneRoom())
	if !l.wide {
		t.Fatalf("900px pane layout = %+v, want wide", l)
	}
	if w.prompt == nil || w.prompt.bounds != l.bounds || w.prompt.field != l.field {
		t.Fatalf("prompt geometry = %+v / %+v, want %+v / %+v", w.prompt, w.prompt.field, l.bounds, l.field)
	}
	st := view.Session.SearchStatus()
	statusNode, ok := findNode(s, locales.FindPosition(st.Selected, st.Total), gfx.RoleStatus, 0)
	if !ok {
		t.Fatalf("no status node for %q", locales.FindPosition(st.Selected, st.Total))
	}
	prevNode, ok := findNode(s, locales.FindPrevious(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("prev button missing")
	}
	nextNode, ok := findNode(s, locales.FindNext(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("next button missing")
	}
	closeNode, ok := findNode(s, locales.Close(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("close button missing")
	}
	if !rectIn(statusNode.Bounds, w.prompt.bounds) || !rectIn(prevNode.Bounds, w.prompt.bounds) ||
		!rectIn(nextNode.Bounds, w.prompt.bounds) || !rectIn(closeNode.Bounds, w.prompt.bounds) {
		t.Fatalf("find controls outside prompt %+v: status=%+v prev=%+v next=%+v close=%+v",
			w.prompt.bounds, statusNode.Bounds, prevNode.Bounds, nextNode.Bounds, closeNode.Bounds)
	}
	// Clicking the middle of the status text must not reach the next button.
	before := view.Session.SearchStatus().Selected
	if err := s.Click(statusNode.Bounds.X+statusNode.Bounds.Width/2, statusNode.Bounds.Y+statusNode.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := view.Session.SearchStatus().Selected; got != before {
		t.Fatalf("clicking status changed selected %d -> %d", before, got)
	}
	if w.prompt == nil {
		t.Fatal("clicking status closed prompt")
	}
	// Each button hits only itself.
	clickNode(t, s, prevNode)
	if got := view.Session.SearchStatus().Selected; got == before {
		t.Fatalf("prev did not change selected from %d", before)
	}
	if w.prompt == nil {
		t.Fatal("prev closed prompt")
	}
	clickNth(t, s, locales.FindNext(), gfx.RoleButton, 0)
	if got := view.Session.SearchStatus().Selected; got != before {
		t.Fatalf("next after prev selected %d, want %d", got, before)
	}
	clickNode(t, s, closeNode)
	if w.prompt != nil {
		t.Fatalf("close did not close prompt: %+v", w.prompt)
	}
}

func TestFindBarExtremeNarrowSplitTypeableAndInsidePrompt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'needle\\r\\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "needle") }) {
		t.Fatal("output missing")
	}
	if err := s.Resize(483, 600); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := s.Keys("alt+shift+right"); err != nil {
			t.Fatal(err)
		}
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		view = w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "needle") }) {
			t.Fatal("new pane output missing")
		}
	}
	room := w.focusedPaneRoom()
	if room.Width >= 140 {
		t.Fatalf("focused pane width = %v, want extreme narrow (<140)", room.Width)
	}
	if err := s.Keys("ctrl+shift+f"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prompt == nil {
		t.Fatal("prompt missing")
	}
	l := layoutFind(room)
	if !l.compact {
		t.Fatalf("layout = %+v, want compact at width %v", l, room.Width)
	}
	if w.prompt.bounds != l.bounds || w.prompt.field != l.field {
		t.Fatalf("prompt geometry = %+v/%+v, want %+v/%+v", w.prompt.bounds, w.prompt.field, l.bounds, l.field)
	}
	if !rectIn(w.prompt.bounds, room) || w.prompt.field.Width <= 0 {
		t.Fatalf("prompt %+v field %+v outside pane %+v", w.prompt.bounds, w.prompt.field, room)
	}
	if _, ok := findNode(s, locales.FindPrevious(), gfx.RoleButton, 0); ok {
		t.Fatal("compact find bar kept prev button")
	}
	if _, ok := findNode(s, locales.FindNext(), gfx.RoleButton, 0); ok {
		t.Fatal("compact find bar kept next button")
	}
	for _, n := range s.Access() {
		if n.Role == gfx.RoleStatus && rectIn(n.Bounds, w.prompt.bounds) && n.Label != "" {
			t.Fatalf("compact find bar kept status node %q", n.Label)
		}
	}
	closeNode, ok := findNode(s, locales.Close(), gfx.RoleButton, 0)
	if !ok || !rectIn(closeNode.Bounds, w.prompt.bounds) {
		t.Fatalf("close node = %+v ok=%v, want inside prompt %+v", closeNode, ok, w.prompt.bounds)
	}
	// The compact bar still receives typed text.
	if err := s.Type("needle"); err != nil {
		t.Fatalf("typing into compact find bar: %v", err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prompt == nil || w.prompt.query != "needle" {
		t.Fatalf("prompt after typing = %+v", w.prompt)
	}
	if !pumpUntil(t, s, func() bool { return view.Session.SearchStatus().Total > 0 }) {
		t.Fatalf("compact search status = %+v", view.Session.SearchStatus())
	}
	clickNode(t, s, closeNode)
	if w.prompt != nil {
		t.Fatalf("close did not close compact prompt: %+v", w.prompt)
	}
}

func TestDesktopFourPanesCombinedFindScrollbarAutoscroll(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	script := "printf 'needle top\\r\\n'; i=0; while [ $i -lt 80 ]; do printf 'row %03d\\r\\n' \"$i\"; i=$((i+1)); done; printf 'END\\r\\n'; cat"
	w, s := openTest(t, cfg, "/bin/sh", "-c", script)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "END") }) {
		t.Fatal("first pane output missing")
	}
	if err := s.Resize(1600, 600); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := s.Keys("alt+shift+right"); err != nil {
			t.Fatal(err)
		}
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		view = w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "END") }) {
			t.Fatal("new pane output missing")
		}
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	pane := w.focusedPaneRoom()
	if pane.Width < findCompactWidth || pane.Width >= findNarrow {
		t.Fatalf("four-pane width = %v, want narrow layout range", pane.Width)
	}
	if err := s.Keys("ctrl+shift+f"); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("needle"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return view.Session.SearchStatus().Selected > 0 }) {
		t.Fatalf("search status = %+v", view.Session.SearchStatus())
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	st := view.Session.SearchStatus()
	statusNode, ok := findNode(s, locales.FindPosition(st.Selected, st.Total), gfx.RoleStatus, 0)
	if !ok || !rectIn(statusNode.Bounds, w.prompt.bounds) {
		t.Fatalf("status node %+v ok=%v not inside narrow prompt %+v", statusNode, ok, w.prompt.bounds)
	}
	before := st.Selected
	clickNode(t, s, statusNode)
	if got := view.Session.SearchStatus().Selected; got != before {
		t.Fatalf("status click changed selected %d -> %d with four panes", before, got)
	}
	// A scrollbar drag works in the narrowed focused pane while find is open.
	sb := view.Session.Scrollbar()
	if sb.Total <= sb.Len {
		t.Fatalf("pane scrollbar = %+v, want scrollback", sb)
	}
	innerH := pane.Height - 4
	thumbH := innerH * float32(sb.Len) / float32(sb.Total)
	if thumbH < 24 {
		thumbH = 24
	}
	if thumbH > innerH {
		thumbH = innerH
	}
	x := pane.X + pane.Width - 6
	y := pane.Y + pane.Height - 2 - thumbH/2
	if err := s.Move(pane.X+pane.Width/2, pane.Y+pane.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := s.Press(x, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(x, pane.Y+4); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(x, pane.Y+4); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := view.Session.Scrollbar().Offset; got != 0 {
		t.Fatalf("scrollbar drag in narrow pane offset = %d, want 0", got)
	}
	if sel := view.SelectionText(); sel != "" {
		t.Fatalf("scrollbar drag selected text %q", sel)
	}
	// Esc closes the find bar; a selection autoscroll still runs in the pane.
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prompt != nil {
		t.Fatal("Esc did not close find bar with four panes")
	}
	view.Session.Scroll(1000)
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	inner := view.InnerBounds()
	cw, ch := view.CellSize()
	if err := s.Press(inner.X+2*cw+2, inner.Y+3*ch+5); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(inner.X+2*cw+2, 5); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	start := view.Session.Scrollbar().Offset
	if start <= 0 {
		t.Fatalf("setup offset = %d, want scrollback above bottom", start)
	}
	advance40(t, s)
	if got := view.Session.Scrollbar().Offset; got != start-1 {
		t.Fatalf("autoscroll in narrow pane offset %d -> %d, want %d", start, got, start-1)
	}
	if err := s.Release(inner.X+2*cw+2, 5); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	stopped := view.Session.Scrollbar().Offset
	advance40(t, s)
	advance40(t, s)
	if got := view.Session.Scrollbar().Offset; got != stopped {
		t.Fatalf("autoscroll did not stop in narrow pane: %d -> %d", stopped, got)
	}
}

var _ = app.AccessNode{}

func TestFindLayoutShortHeights(t *testing.T) {
	for _, width := range []float32{900, 400, 300, 299, 200, 152, 151, 60} {
		for _, height := range []float32{20, 30, 40, 48, 56, 120} {
			room := gfx.Rect{X: 30, Y: 40, Width: width, Height: height}
			l := layoutFind(room)
			if !rectIn(l.bounds, room) {
				t.Fatalf("width %v height %v: prompt %+v outside pane %+v", width, height, l.bounds, room)
			}
			if l.bounds.Height > height+promptEps {
				t.Fatalf("width %v height %v: prompt height %v exceeds pane", width, height, l.bounds.Height)
			}
			required := findHeight
			if width < findNarrow {
				required += findScopeHeight
			}
			wantCompact := width < findCompactWidth || height < required
			if l.compact != wantCompact {
				t.Fatalf("width %v height %v: compact=%v want %v (layout %+v)", width, height, l.compact, wantCompact, l)
			}
			active := []gfx.Rect{l.field, l.close}
			if l.showButtons {
				active = append(active, l.prev, l.next)
			}
			if l.showStatus && l.wide {
				active = append(active, l.status)
			}
			if l.showScope {
				active = append(active, l.scopeLabel, l.scopeStatus)
			}
			for i, r := range active {
				if !rectIn(r, l.bounds) {
					t.Fatalf("width %v height %v: rect %d %+v outside prompt %+v", width, height, i, r, l.bounds)
				}
				for j := i + 1; j < len(active); j++ {
					if rectOverlap(r, active[j]) {
						t.Fatalf("width %v height %v: rect %d overlaps %d", width, height, i, j)
					}
				}
			}
			if l.field.Width <= 0 || l.close.Width <= 0 || l.close.Height <= 0 {
				t.Fatalf("width %v height %v: unusable field/close: %+v", width, height, l)
			}
			if l.compact {
				if l.showButtons || l.showScope || l.wide {
					t.Fatalf("width %v height %v: compact layout kept rows: %+v", width, height, l)
				}
				wantH := min(findHeight, height)
				if l.bounds.Height != wantH {
					t.Fatalf("width %v height %v: compact height %v, want %v", width, height, l.bounds.Height, wantH)
				}
			} else if l.bounds.Height != required {
				t.Fatalf("width %v height %v: layout height %v, want %v", width, height, l.bounds.Height, required)
			}
		}
	}
}

func TestFindLayoutCompactCloseIconFits(t *testing.T) {
	for _, width := range []float32{8, 12, 14, 16, 20, 24, 28, 32, 40, 56.875} {
		for _, height := range []float32{20, 30, 38, 56, 120} {
			room := gfx.Rect{X: 5, Y: 7, Width: width, Height: height}
			l := layoutFind(room)
			if !l.compact {
				t.Fatalf("width %v: layout not compact: %+v", width, l)
			}
			if !rectIn(l.bounds, room) || l.bounds.Height > height+promptEps {
				t.Fatalf("width %v height %v: prompt %+v outside pane %+v", width, height, l.bounds, room)
			}
			if l.field.Width <= 0 || l.close.Width <= 0 || l.close.Height <= 0 {
				t.Fatalf("width %v height %v: field %+v close %+v not clickable", width, height, l.field, l.close)
			}
			if rectOverlap(l.field, l.close) || !rectIn(l.field, l.bounds) || !rectIn(l.close, l.bounds) {
				t.Fatalf("width %v height %v: field %+v close %+v overlap/overflow prompt %+v", width, height, l.field, l.close, l.bounds)
			}
			icon, ok := buttonIconRect(l.close)
			if !ok || !rectIn(icon, l.close) {
				t.Fatalf("width %v height %v: close icon %+v (ok=%v) outside close %+v", width, height, icon, ok, l.close)
			}
		}
	}
}
