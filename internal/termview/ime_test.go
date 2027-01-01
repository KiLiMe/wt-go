//go:build linux || darwin

package termview

import (
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/palette"
	"vivaterm/internal/terminal"
)

func openIMEView(t *testing.T, script string, v *View, width, height int) (*terminal.Session, *headless.Session) {
	t.Helper()
	s := startView(t, script)
	v.Session = s
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(win.Close)
	if err := win.Resize(width, height); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := win.ClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	return s, win
}

func frameUntil(t *testing.T, win *headless.Session, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
}

func approx(got, want float32) bool { return math.Abs(float64(got-want)) < 0.01 }

func requireEditor(t *testing.T, win *headless.Session, v *View, value string, wantColor gfx.Color) *app.Editor {
	t.Helper()
	ed := win.Snapshot().Editor
	if ed == nil {
		t.Fatal("snapshot has no native editor")
	}
	if !ed.Terminal || ed.Value != value || !ed.Composing {
		t.Fatalf("editor = %+v, want terminal preedit %q", ed, value)
	}
	if ed.FontSize != v.EffectiveFontSize() || ed.Weight != v.Weight || ed.MonoFace != v.Face {
		t.Fatalf("editor metric = size %v weight %v face %v; want %v %v %v",
			ed.FontSize, ed.Weight, ed.MonoFace, v.EffectiveFontSize(), v.Weight, v.Face)
	}
	if ed.Color != wantColor {
		t.Fatalf("editor color = %+v, want %+v", ed.Color, wantColor)
	}
	if ed.Bounds.X < v.InnerBounds().X || ed.Bounds.Y < v.InnerBounds().Y ||
		ed.Bounds.X+ed.Bounds.Width > v.InnerBounds().X+v.InnerBounds().Width+0.01 ||
		ed.Bounds.Y+ed.Bounds.Height > v.InnerBounds().Y+v.InnerBounds().Height+0.01 {
		t.Fatalf("editor bounds %+v outside inner grid %+v", ed.Bounds, v.InnerBounds())
	}
	if ed.Bounds.X < v.cursor.X-0.01 || ed.Bounds.Y < v.cursor.Y-0.01 {
		t.Fatalf("editor bounds %+v start before cursor %+v", ed.Bounds, v.cursor)
	}
	return ed
}

func TestIMEPreeditUsesTerminalFaceMetricsAndRowBounds(t *testing.T) {
	v := &View{
		Face:     gfx.MonoStack(gfx.MonoFamily("Hack"), "Noto Mono"),
		Weight:   600,
		FontSize: 16,
		PaddingX: 16, PaddingY: 9,
		LineHeight: 1.2,
		Selection:  0x336699,
	}
	s, win := openIMEView(t, "printf 'READY\\r\\n'; cat", v, 640, 320)
	waitHeadless(t, s, win, "READY")
	text := "你好世界组合测试"
	if err := win.Compose(text); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	ed := requireEditor(t, win, v, text, gfx.RGB(220, 222, 228))
	if ed.Composition != [2]int{0, 8} {
		t.Fatalf("composition = %v, want [0 8]", ed.Composition)
	}
	if ed.Selection != [2]int{0, 0} {
		t.Fatalf("selection = %v, want [0 0] to keep the candidate at the cursor", ed.Selection)
	}
	cw, _ := v.CellSize()
	inner := v.InnerBounds()
	cols := int(inner.Width / cw)
	gridRight := inner.X + float32(cols)*cw
	if !approx(ed.Bounds.X+ed.Bounds.Width, gridRight) {
		t.Fatalf("preedit row right = %v, want grid right %v (bounds %+v)", ed.Bounds.X+ed.Bounds.Width, gridRight, ed.Bounds)
	}
	if ed.Bounds.Width < 16*cw {
		t.Fatalf("preedit bounds width = %v, want at least 16 cells (%v) for 8 Han characters", ed.Bounds.Width, 16*cw)
	}
	// Start and height stay on the cursor cell; the extra width is only to the
	// right so the candidate window remains at the cursor.
	if !approx(ed.Bounds.X, v.cursor.X) || !approx(ed.Bounds.Y, v.cursor.Y) || !approx(ed.Bounds.Height, v.cursor.Height) {
		t.Fatalf("bounds %+v do not start/height at cursor %+v", ed.Bounds, v.cursor)
	}
	if v.cursor.X < v.InnerBounds().X-0.01 {
		t.Fatalf("cursor x %v starts before the padded inner grid %v", v.cursor.X, v.InnerBounds())
	}
	// A short composition keeps the same face/weight/color and clears on commit.
	if err := win.Type("你"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if ed := win.Snapshot().Editor; ed == nil || ed.Composing || ed.Value != "" {
		t.Fatalf("editor after commit = %+v", ed)
	}
}

func TestIMEPreeditBoundsFollowResizeZoomPaddingAndScrollbar(t *testing.T) {
	v := &View{
		Face:     gfx.MonoSystem,
		Weight:   400,
		FontSize: 15,
		PaddingX: 4, PaddingY: 8,
	}
	s, win := openIMEView(t, "stty raw -echo 2>/dev/null || true; i=0; while [ $i -lt 80 ]; do printf 'line %03d\\r\\n' \"$i\"; i=$((i+1)); done; printf 'READY\\r\\n'; cat", v, 600, 260)
	waitHeadless(t, s, win, "READY")
	frameUntil(t, win, "scrollback", func() bool { return v.Session.Scrollbar().Total > v.Session.Scrollbar().Len })
	if err := win.Compose("世界"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	ed := requireEditor(t, win, v, "世界", gfx.RGB(220, 222, 228))
	pane := v.paneBounds
	barLeft := pane.X + pane.Width - scrollbarTrackWidth
	if !approx(ed.Bounds.X+ed.Bounds.Width, barLeft) || ed.Bounds.X+ed.Bounds.Width > barLeft+0.01 {
		t.Fatalf("preedit right = %v, want scrollbar track left %v (bounds %+v)", ed.Bounds.X+ed.Bounds.Width, barLeft, ed.Bounds)
	}
	// Resize recomputes bounds from the new pane and cell geometry.
	if err := win.Resize(320, 180); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	ed = requireEditor(t, win, v, "世界", gfx.RGB(220, 222, 228))
	if ed.Bounds.X+ed.Bounds.Width > imeRightLimit(v)+0.01 {
		t.Fatalf("resized bounds %+v enter scrollbar/pane limit %v", ed.Bounds, imeRightLimit(v))
	}
	if ed.Bounds.Width >= 600-v.PaddingX*2 {
		t.Fatalf("resized bounds width did not shrink: %v", ed.Bounds.Width)
	}
	// Local zoom updates the effective size and cell height with it.
	oldSize := v.EffectiveFontSize()
	v.ZoomFont(2)
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	ed = requireEditor(t, win, v, "世界", gfx.RGB(220, 222, 228))
	if ed.FontSize != oldSize+2 || !approx(ed.Bounds.Height, v.cursor.Height) {
		t.Fatalf("zoomed editor = size %v height %v cursor %v", ed.FontSize, ed.Bounds.Height, v.cursor.Height)
	}
	for _, lim := range []float32{imeRightLimit(v)} {
		if ed.Bounds.X+ed.Bounds.Width > lim+0.01 {
			t.Fatalf("zoomed bounds %+v exceed pane limit %v", ed.Bounds, lim)
		}
	}
}

func imeRightLimit(v *View) float32 {
	inner := v.InnerBounds()
	right := inner.X + inner.Width
	if cw := v.cellW; cw > 0 {
		if cols := int(inner.Width / cw); cols > 0 {
			right = inner.X + float32(cols)*cw
		}
	}
	if v.Session != nil && scrollbarScrolls(v.Session.Scrollbar()) && v.paneBounds.Width > 0 {
		if bar := v.paneBounds.X + v.paneBounds.Width - scrollbarTrackWidth; bar < right {
			right = bar
		}
	}
	return right
}

func TestIMEPreeditBoundsAtRightAndBottomEdges(t *testing.T) {
	v := &View{Face: gfx.MonoSystem, FontSize: 15, PaddingX: 12, PaddingY: 8}
	s, win := openIMEView(t, "stty raw -echo 2>/dev/null || true; printf 'READY\\r\\n'; cat", v, 420, 160)
	waitHeadless(t, s, win, "READY")
	if err := s.Text("\x1b[999;999H", false); err != nil {
		t.Fatal(err)
	}
	frameUntil(t, win, "bottom-right cursor", func() bool {
		inner := v.InnerBounds()
		cw, ch := v.CellSize()
		cols, rows := max(1, int(inner.Width/cw)), max(1, int(inner.Height/ch))
		wantX := inner.X + float32(cols-1)*cw
		wantY := inner.Y + float32(rows-1)*ch
		return approx(v.cursor.X, wantX) && approx(v.cursor.Y, wantY)
	})
	if err := win.Compose("边缘组合"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	ed := requireEditor(t, win, v, "边缘组合", gfx.RGB(220, 222, 228))
	inner := v.InnerBounds()
	if ed.Bounds.X < v.cursor.X-0.01 || ed.Bounds.Y < v.cursor.Y-0.01 ||
		ed.Bounds.X+ed.Bounds.Width > inner.X+inner.Width+0.01 ||
		ed.Bounds.Y+ed.Bounds.Height > inner.Y+inner.Height+0.01 {
		t.Fatalf("edge editor bounds %+v exceeds pane/inner %+v", ed.Bounds, inner)
	}
	cw, ch := v.CellSize()
	// At the last column only one cell remains on the row. Viva draws a
	// terminal preedit on one line clipped to Bounds, so this four-Han
	// composition (eight cells) can only show its first cell here; the editor
	// state still holds the full text.
	if !approx(ed.Bounds.Width, cw) || !approx(ed.Bounds.Height, ch) {
		t.Fatalf("edge editor bounds %+v = %vx%v, want one remaining cell %vx%v", ed.Bounds, ed.Bounds.Width, ed.Bounds.Height, cw, ch)
	}
	if ed.Bounds.Width >= 8*cw {
		t.Fatalf("edge editor width %v unexpectedly fits eight Han cells %v", ed.Bounds.Width, 8*cw)
	}
}

func TestIMEPreeditFollowsAltScreenAndScrollViewport(t *testing.T) {
	v := &View{Face: gfx.MonoSystem, FontSize: 15, PaddingX: 8, PaddingY: 6}
	s, win := openIMEView(t, "stty raw -echo 2>/dev/null || true; i=0; while [ $i -lt 60 ]; do printf 'scroll %03d\\r\\n' \"$i\"; i=$((i+1)); done; printf 'READY\\r\\n'; cat", v, 420, 180)
	waitHeadless(t, s, win, "READY")
	if err := win.Compose("你"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	mainBounds := win.Snapshot().Editor.Bounds
	// Scroll back one line: bounds must stay inside the pane and later return
	// to the cursor cell at the bottom.
	if err := win.Scroll(gfx.ScrollEvent{X: v.InnerBounds().X + 10, Y: v.InnerBounds().Y + 10, DeltaY: -48}); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	ed := win.Snapshot().Editor
	if ed == nil || !ed.Composing {
		t.Fatalf("scroll dropped composition: %+v", ed)
	}
	inner := v.InnerBounds()
	if ed.Bounds.Y < inner.Y-0.01 || ed.Bounds.Y+ed.Bounds.Height > inner.Y+inner.Height+0.01 {
		t.Fatalf("scrolled bounds outside viewport: %+v in %+v", ed.Bounds, inner)
	}
	if err := win.Scroll(gfx.ScrollEvent{X: inner.X + 10, Y: inner.Y + 10, DeltaY: 48}); err != nil {
		t.Fatal(err)
	}
	frameUntil(t, win, "cursor back at bottom", func() bool {
		return win.Snapshot().Editor != nil && approx(win.Snapshot().Editor.Bounds.Y, mainBounds.Y)
	})
	// Entering and leaving the alternate screen moves the cursor and updates
	// the preedit geometry from the new cursor row.
	if err := s.Text("\x1b[?1049h\x1b[3;4H", false); err != nil {
		t.Fatal(err)
	}
	frameUntil(t, win, "alternate screen", func() bool { return s.AltScreen() })
	if ed := win.Snapshot().Editor; ed == nil || !ed.Composing {
		t.Fatalf("alt screen lost preedit: %+v", ed)
	}
	altBounds := win.Snapshot().Editor.Bounds
	if !approx(altBounds.Y, v.InnerBounds().Y+2*v.cellH) || !approx(altBounds.X, v.InnerBounds().X+3*v.cellW) {
		t.Fatalf("alt preedit bounds = %+v, want row 2 col 3 (%v,%v)", altBounds, v.InnerBounds().X+3*v.cellW, v.InnerBounds().Y+2*v.cellH)
	}
	if err := s.Text("\x1b[?1049l", false); err != nil {
		t.Fatal(err)
	}
	frameUntil(t, win, "main screen restored", func() bool { return !s.AltScreen() })
	ed = win.Snapshot().Editor
	if ed == nil || !ed.Composing || ed.Bounds.Y == altBounds.Y {
		t.Fatalf("main screen preedit = %+v (alt y %v)", ed, altBounds.Y)
	}
}

func TestIMEPreeditColorMatchesForegroundOpacityAndPalette(t *testing.T) {
	s := startView(t, "printf 'READY\\r\\n'; cat")
	waitView(t, s, "READY", func() bool { return strings.Contains(s.Contents(), "READY") })
	s.SetColors(palette.Colors{Foreground: 0x123456, Background: 0x000000})
	v := &View{Session: s, Face: gfx.MonoSystem, FontSize: 15, Opacity: 0.5, PaddingX: 8, PaddingY: 6}
	// Before the first paint the fallback color comes from the session's
	// configured default foreground, not a stale hard-coded color.
	input := v.Text(app.TextInputContext{Terminal: true})
	if input == nil {
		t.Fatal("no preedit input before first paint")
	}
	want := gfx.RGBA(0x12, 0x34, 0x56, 0.5)
	if input.Color != want {
		t.Fatalf("fallback preedit color = %+v, want %+v", input.Color, want)
	}
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(win.Close)
	if err := win.Resize(420, 180); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := win.ClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := win.Compose("拼"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	ed := requireEditor(t, win, v, "拼", want)
	if !approx(ed.Color.Alpha, 0.5) {
		t.Fatalf("preedit alpha = %v, want 0.5", ed.Color.Alpha)
	}
	// Switching the terminal palette updates the preedit foreground on the
	// next paint, still faded by the view's opacity.
	s.SetColors(palette.Colors{Foreground: 0xabcdef, Background: 0x000000})
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	ed = requireEditor(t, win, v, "拼", gfx.RGBA(0xab, 0xcd, 0xef, 0.5))
}

func TestIMEPreeditStateTransitions(t *testing.T) {
	s := startView(t, "stty raw -echo 2>/dev/null || true; printf 'READY\\r\\n'; cat")
	waitView(t, s, "READY", func() bool { return strings.Contains(s.Contents(), "READY") })
	v := &View{Session: s}
	marked := func(text string) app.TextState {
		t.Helper()
		end := utf8.RuneCountInString(text)
		st, err := v.textEvent(app.TextEvent{Kind: app.TextSetMarked, Text: text,
			MarkedSelection: app.TextRange{Start: end, End: end}})
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	st := marked("ni")
	if !st.Composing || st.Value != "ni" || st.Composition != (app.TextRange{Start: 0, End: 2}) ||
		st.Selection != (app.TextRange{Start: 0, End: 0}) {
		t.Fatalf("marked state = %+v", st)
	}
	// An empty marked string ends the composition, as platforms send when
	// cancelling or clearing the marked text.
	st = marked("")
	if st.Composing || st.Value != "" {
		t.Fatalf("empty marked state = %+v", st)
	}
	marked("hao")
	st, _ = v.textEvent(app.TextEvent{Kind: app.TextUnmark})
	if st.Composing || st.Value != "" {
		t.Fatalf("unmark state = %+v", st)
	}
	marked("x")
	st, _ = v.textEvent(app.TextEvent{Kind: app.TextCancelComposition})
	if st.Composing || st.Value != "" {
		t.Fatalf("cancel state = %+v", st)
	}
	// A selection event during composition preserves the terminal preedit.
	marked("a")
	st, _ = v.textEvent(app.TextEvent{Kind: app.TextSetSelection, Selection: app.TextRange{Start: 0, End: 1}})
	if !st.Composing || st.Value != "a" {
		t.Fatalf("selection cleared preedit: %+v", st)
	}
	// Paste-no-text changes nothing; a real paste commits and clears.
	before := v.preedit
	st, _ = v.textEvent(app.TextEvent{Kind: app.TextPasteNoText})
	if st != before {
		t.Fatalf("paste-no-text changed preedit: %+v -> %+v", before, st)
	}
	st, err := v.textEvent(app.TextEvent{Kind: app.TextPaste, Text: "粘贴"})
	if err != nil {
		t.Fatal(err)
	}
	if st.Composing || st.Value != "" {
		t.Fatalf("paste state = %+v", st)
	}
	waitView(t, s, "paste output", func() bool { return strings.Contains(s.Contents(), "粘贴") })
}

func TestIMEPreeditClearedWhenPaintedUnfocused(t *testing.T) {
	s := startView(t, "printf 'READY\\r\\n'; cat")
	waitView(t, s, "READY", func() bool { return strings.Contains(s.Contents(), "READY") })
	v := &View{Session: s, Face: gfx.MonoSystem, FontSize: 15, PaddingX: 8, PaddingY: 6}
	focused := true
	var inv app.Invalidator
	config := app.Config{
		Title: "ime unfocused", Width: 420, Height: 180, Invalidator: &inv,
		Paint: func(c *gfx.Canvas, size gfx.Size) {
			bounds := gfx.Rect{Width: size.Width, Height: size.Height}
			id := gfx.Item(1)
			c.HitWithOptions(id, bounds, "Terminal", gfx.HitOptions{Role: gfx.RoleTerminal})
			c.RequestFocusOnce(id)
			v.Paint(c, bounds, focused)
		},
		TextInput: v.Text,
	}
	win, err := headless.Open(config, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(win.Close)
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := win.ClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := win.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if st := v.Text(app.TextInputContext{Terminal: true}); st == nil || !st.State.Composing {
		t.Fatalf("preedit before unfocused paint = %+v", st)
	}
	focused = false
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if st := v.Text(app.TextInputContext{Terminal: true}); st == nil || st.State.Composing {
		t.Fatalf("unfocused Paint kept preedit: %+v", st)
	}
	if ed := win.Snapshot().Editor; ed != nil && (ed.Composing || ed.Value != "") {
		t.Fatalf("unfocused Paint kept editor composition: %+v", ed)
	}
	focused = true
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	click := win.ClickLabel("Terminal")
	if click != nil {
		t.Fatal(click)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if ed := win.Snapshot().Editor; ed == nil || ed.Composing || ed.Value != "" {
		t.Fatalf("preedit resurrected after refocus: %+v", ed)
	}
}
