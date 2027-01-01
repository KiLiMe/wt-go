//go:build linux || darwin

package termview

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/pty"
)

func startLinkCols(t *testing.T, cols, rows int, raw string, tracking bool) (*terminal.Session, *View) {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "data.bin")
	if err := os.WriteFile(data, []byte(raw+"\r\nEND\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "run.sh")
	body := "#!/bin/sh\n"
	if tracking {
		body += "printf '\\x1b[?1000h'\n"
	}
	body += "cat " + imageShellQuote(data) + "\nsleep 5\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", script}, Cols: cols, Rows: rows}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(s.Contents(), "END") {
		s.Drain()
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for wrapped link output, screen %q", s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
	return s, &View{
		Session: s,
		Links:   LinkSettings{Open: true, Program: true, URL: true, Path: true, Hover: true},
		cellW:   8, cellH: 16,
		bounds: gfx.Rect{Width: float32(cols * 8), Height: float32(rows * 16)},
	}
}

func linkHitAt(v *View, row, col int) linkHit {
	cols, rows := v.Session.Size()
	return v.linkAt(col, row, 0, cols, rows)
}

func scanLink(t *testing.T, v *View, want string) linkHit {
	t.Helper()
	cols, rows := v.Session.Size()
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			if h := v.linkAt(c, r, 0, cols, rows); h.ok && h.text == want {
				return h
			}
		}
	}
	t.Fatalf("link %q not found in viewport %dx%d; screen %q", want, cols, rows, v.Session.Contents())
	return linkHit{}
}

func clickLink(v *View, row, col int, mods gfx.Modifiers) {
	x := v.bounds.X + float32(col)*v.cellW + v.cellW/2
	y := v.bounds.Y + float32(row)*v.cellH + v.cellH/2
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Modifiers: mods, X: x, Y: y})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, Modifiers: mods, X: x, Y: y})
}

func TestWrappedURLClickEveryRow(t *testing.T) {
	const cols, rows = 20, 10
	url := "https://example.com/" + strings.Repeat("a", 19)
	raw := "see " + url + "."
	s, v := startLinkCols(t, cols, rows, raw, false)
	var opened []string
	v.OnOpenLink = func(kind, link, dir string) { opened = append(opened, kind+":"+link) }
	hit := linkHitAt(v, 1, 5)
	if !hit.ok || hit.kind != "url" || hit.text != url {
		t.Fatalf("wrapped URL hit = %+v, want %q", hit, url)
	}
	if len(hit.segments) != 3 ||
		hit.segments[0] != (linkSegment{0, 4, 19}) ||
		hit.segments[1] != (linkSegment{1, 0, 19}) ||
		hit.segments[2] != (linkSegment{2, 0, 2}) {
		t.Fatalf("wrapped URL segments = %+v", hit.segments)
	}
	if linkHitAt(v, 0, 2).ok || linkHitAt(v, 2, 3).ok {
		t.Fatal("non-link padding/period hit a wrapped link")
	}
	for _, c := range [][2]int{{10, 0}, {5, 1}, {1, 2}} {
		clickLink(v, c[1], c[0], 0)
	}
	want := "url:" + url
	if len(opened) != 3 || opened[0] != want || opened[1] != want || opened[2] != want {
		t.Fatalf("opened = %q, want three full URLs", opened)
	}
	if s.Selection() != "" {
		t.Fatalf("click left selection %q", s.Selection())
	}
}

func TestWrappedPathQuotedAndPunctuation(t *testing.T) {
	t.Run("path with place", func(t *testing.T) {
		const cols, rows = 20, 10
		path := "/tmp/" + strings.Repeat("a", 20) + ".go:12:3"
		_, v := startLinkCols(t, cols, rows, "open "+path, false)
		hit := scanLink(t, v, path)
		if len(hit.segments) != 2 || hit.kind != "path" {
			t.Fatalf("wrapped path = %+v", hit)
		}
		var opened []string
		v.OnOpenLink = func(kind, link, dir string) { opened = append(opened, kind+":"+link) }
		for _, seg := range hit.segments {
			clickLink(v, seg.row, seg.x0+1, 0)
		}
		if len(opened) != 2 || opened[0] != "path:"+path || opened[1] != "path:"+path {
			t.Fatalf("wrapped path clicks = %q", opened)
		}
	})
	t.Run("quoted spaces", func(t *testing.T) {
		const cols, rows = 16, 10
		want := "/tmp/my long notes/a.md"
		_, v := startLinkCols(t, cols, rows, "open \"/tmp/my long notes/a.md\" now", false)
		hit := scanLink(t, v, want)
		if len(hit.segments) < 2 {
			t.Fatalf("quoted wrapped path segments = %+v", hit.segments)
		}
	})
	t.Run("option value", func(t *testing.T) {
		_, v := startLinkCols(t, 10, 10, "--out=build/app.js", false)
		hit := scanLink(t, v, "build/app.js")
		if len(hit.segments) < 2 {
			t.Fatalf("option wrapped path segments = %+v", hit.segments)
		}
	})
	t.Run("compiler trailing colon", func(t *testing.T) {
		_, v := startLinkCols(t, 8, 10, "main.go:12:3: undefined", false)
		scanLink(t, v, "main.go:12:3")
	})
	t.Run("trailing punctuation on second row", func(t *testing.T) {
		const cols, rows = 20, 10
		_, v := startLinkCols(t, cols, rows, "https://example.com/a.", false)
		hit := linkHitAt(v, 1, 0)
		if !hit.ok || hit.text != "https://example.com/a" {
			t.Fatalf("wrapped URL with trailing period = %+v", hit)
		}
		if p := linkHitAt(v, 1, 1); p.ok {
			t.Fatalf("trailing period hit link: %+v", p)
		}
	})
}

func TestLinkHardNewlineAndSchemes(t *testing.T) {
	_, v := startLinkCols(t, 20, 10, "https://a.example/x\r\nhttps://b.example/y", false)
	h0 := linkHitAt(v, 0, 6)
	h1 := linkHitAt(v, 1, 6)
	if !h0.ok || h0.text != "https://a.example/x" || len(h0.segments) != 1 || h0.segments[0].row != 0 {
		t.Fatalf("first hard line = %+v", h0)
	}
	if !h1.ok || h1.text != "https://b.example/y" || len(h1.segments) != 1 || h1.segments[0].row != 1 {
		t.Fatalf("second hard line = %+v", h1)
	}
	for _, u := range []string{
		"ftp://example.com/" + strings.Repeat("f", 15),
		"file:///tmp/" + strings.Repeat("p", 15),
		"mailto:someone@example.com",
	} {
		_, vv := startLinkCols(t, 20, 10, "see "+u, false)
		h := scanLink(t, vv, u)
		if h.kind != "url" {
			t.Fatalf("%q kind = %q", u, h.kind)
		}
	}
}

func TestWrappedHyperlinkAndWidePath(t *testing.T) {
	const cols, rows = 20, 10
	uri := "https://example.org/x"
	raw := "pre\x1b]8;;" + uri + "\x1b\\" + strings.Repeat("h", 45) + "\x1b]8;;\x1b\\post"
	_, v := startLinkCols(t, cols, rows, raw, false)
	var opened []string
	v.OnOpenLink = func(kind, link, dir string) { opened = append(opened, kind+":"+link) }
	hit := linkHitAt(v, 1, 5)
	if !hit.ok || hit.kind != "program" || hit.text != uri {
		t.Fatalf("wrapped OSC 8 hit = %+v", hit)
	}
	if len(hit.segments) != 3 ||
		hit.segments[0] != (linkSegment{0, 3, 19}) ||
		hit.segments[1] != (linkSegment{1, 0, 19}) ||
		hit.segments[2] != (linkSegment{2, 0, 7}) {
		t.Fatalf("OSC 8 segments = %+v", hit.segments)
	}
	if linkHitAt(v, 0, 1).ok || linkHitAt(v, 2, 9).ok {
		t.Fatal("plain text before/after OSC 8 joined the hyperlink")
	}
	for _, c := range [][2]int{{10, 0}, {5, 1}, {2, 2}} {
		clickLink(v, c[1], c[0], 0)
	}
	if len(opened) != 3 || opened[0] != "program:"+uri || opened[1] != "program:"+uri || opened[2] != "program:"+uri {
		t.Fatalf("wrapped OSC 8 clicks opened %q", opened)
	}
	_, vh := startLinkCols(t, cols, rows, "\x1b]8;;https://short.example/x\x1b\\abcd\x1b]8;;\x1b\\\r\nqrst", false)
	h := linkHitAt(vh, 0, 1)
	if !h.ok || h.kind != "program" || len(h.segments) != 1 || h.segments[0] != (linkSegment{0, 0, 3}) {
		t.Fatalf("hard-newline OSC 8 hit = %+v", h)
	}
	if linkHitAt(vh, 1, 1).ok {
		t.Fatal("hard newline joined OSC 8 cells on the next row")
	}

	wcols, wrows := 10, 10
	_, vw := startLinkCols(t, wcols, wrows, "open /tmp/中文.go", false)
	wp := scanLink(t, vw, "/tmp/中文.go")
	if len(wp.segments) < 2 {
		t.Fatalf("wide wrapped path segments = %+v", wp)
	}
	if h := linkHitAt(vw, 1, 1); !h.ok || h.text != "/tmp/中文.go" {
		t.Fatalf("wide tail hit = %+v", h)
	}
	text := []rune("/tmp/中")
	hit, ok := pathAtLine(text, []int{0, 1, 2, 3, 4, 5, 5}, []int{1, 1, 1, 1, 1, 2, 2}, 6)
	if !ok || hit.text != "/tmp/中" {
		t.Fatalf("wide last-cell tail hit = %+v ok=%v", hit, ok)
	}
}

func TestWrappedLinkShiftMouseReporting(t *testing.T) {
	const cols, rows = 20, 10
	url := "https://example.com/" + strings.Repeat("s", 25)
	_, v := startLinkCols(t, cols, rows, "see "+url, true)
	if !v.Session.MouseTracking() {
		t.Fatal("mouse tracking not enabled")
	}
	if h := linkHitAt(v, 1, 3); h.ok {
		t.Fatalf("wrapped link hit while mouse reporting: %+v", h)
	}
	if h := v.linkAt(3, 1, gfx.ModifierShift, cols, rows); !h.ok || h.text != url || len(h.segments) < 2 {
		t.Fatalf("Shift wrapped link = %+v", h)
	}
	var opened string
	v.OnOpenLink = func(kind, link, dir string) { opened = link }
	clickLink(v, 1, 3, gfx.ModifierShift)
	if opened != url {
		t.Fatalf("Shift click opened %q, want %q", opened, url)
	}
}

func TestWrappedLinkHoverPixelsAndResize(t *testing.T) {
	dir := t.TempDir()
	dataPath := filepath.Join(dir, "data")
	gate := filepath.Join(dir, "gate")
	script := filepath.Join(dir, "run.sh")
	body := "#!/bin/sh\nwhile [ ! -f " + imageShellQuote(gate) + " ]; do sleep 0.01; done\ncat " + imageShellQuote(dataPath) + "\nprintf 'END\\r\\n'\nsleep 5\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", script}}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	v := &View{Session: s, FontSize: 15, Links: LinkSettings{Open: true, URL: true, Hover: true}}
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	if err := win.Resize(420, 220); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	cols, _ := s.Size()
	url := "https://example.com/" + strings.Repeat("w", cols)
	if err := os.WriteFile(dataPath, []byte("see "+url+"\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gate, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(s.Contents(), "END") {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("wrapped URL did not print: %q", s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	blue := [3]uint8{0x4d, 0xa6, 0xff}
	move := func(x, y float32) {
		v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: x, Y: y})
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	move(b.X+6*cw+cw/2, b.Y+ch/2)
	if !v.hoverActive || len(v.hoverSegments) < 2 {
		t.Fatalf("wrapped hover = active:%v segments:%+v", v.hoverActive, v.hoverSegments)
	}
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	for _, seg := range v.hoverSegments {
		x := int(b.X + float32(seg.x0)*cw + 1)
		y := int(b.Y + float32(seg.row)*ch + ch - 2)
		if got := testRGB(img, x, y); got != blue {
			t.Fatalf("hover underline row %d = %v, want %v", seg.row, got, blue)
		}
	}
	oldSegs := append([]linkSegment(nil), v.hoverSegments...)
	move(b.X+1, b.Y+ch/2)
	if v.hoverActive {
		t.Fatalf("hover remained off link: %+v", v.hoverSegments)
	}
	img, _ = win.Image()
	if got := testRGB(img, int(b.X+6*cw+1), int(b.Y+ch-2)); got == blue {
		t.Fatalf("old hover underline remained after pointer left: %v", got)
	}
	move(b.X+6*cw+cw/2, b.Y+ch/2)
	if !v.hoverActive {
		t.Fatal("hover not active before resize")
	}
	if err := win.Resize(260, 220); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	newCols, newRows := s.Size()
	newCW, newCH := v.CellSize()
	pcol := int((v.pointerX - v.bounds.X) / newCW)
	prow := int((v.pointerY - v.bounds.Y) / newCH)
	fresh := v.linkAt(pcol, prow, 0, newCols, newRows)
	if !fresh.ok {
		if v.hoverActive {
			t.Fatalf("hover active under pointer after resize with no link: %+v", v.hoverSegments)
		}
	} else if !v.hoverActive || !sameSegments(v.hoverSegments, fresh.segments) {
		t.Fatalf("hover after resize = %+v active=%v, want fresh %+v (old %+v)", v.hoverSegments, v.hoverActive, fresh.segments, oldSegs)
	}
	hit := scanLink(t, v, url)
	if hit.segments[len(hit.segments)-1].x1 >= newCols {
		t.Fatalf("resized link segments out of bounds: %+v (cols %d)", hit.segments, newCols)
	}
}

func TestWrappedLinkHoverClearedOnScroll(t *testing.T) {
	const cols, rows = 20, 5
	var b strings.Builder
	for range 12 {
		b.WriteString("plain line\r\n")
	}
	url := "https://example.com/" + strings.Repeat("q", 25)
	b.WriteString("see " + url)
	_, v := startLinkCols(t, cols, rows, b.String(), false)
	colsN, rowsN := v.Session.Size()
	row := -1
	for r := 0; r < rowsN && row < 0; r++ {
		for c := 0; c < colsN; c++ {
			if h := v.linkAt(c, r, 0, colsN, rowsN); h.ok && h.text == url {
				row = r
				break
			}
		}
	}
	if row < 0 {
		t.Fatal("wrapped URL not visible")
	}
	v.pointerIn = true
	v.pointerMods = 0
	v.pointerX = v.bounds.X + 6*v.cellW + 2
	v.pointerY = v.bounds.Y + float32(row)*v.cellH + v.cellH/2
	v.updateHover(colsN, rowsN)
	if !v.hoverActive {
		t.Fatal("hover did not activate")
	}
	old := append([]linkSegment(nil), v.hoverSegments...)
	v.Session.Scroll(-1)
	v.Session.Drain()
	v.updateHover(colsN, rowsN)
	if v.hoverActive || len(v.hoverSegments) != 0 {
		t.Fatalf("hover stayed active after scroll moved the link off the pointer (old %+v new %+v)", old, v.hoverSegments)
	}
}

func sameSegments(a, b []linkSegment) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestWrappedLinkHoverClearedBySelectionAndClearScreen(t *testing.T) {
	const cols, rows = 20, 5
	url := "https://example.com/" + strings.Repeat("z", 25)
	_, v := startLinkCols(t, cols, rows, "see "+url, false)
	colsN, rowsN := v.Session.Size()
	v.pointerIn = true
	v.pointerX = v.bounds.X + 6*v.cellW + 2
	v.pointerY = v.bounds.Y + v.cellH/2
	v.updateHover(colsN, rowsN)
	if !v.hoverActive {
		t.Fatal("hover did not activate")
	}
	v.pressed, v.moved = true, true
	v.updateHover(colsN, rowsN)
	if v.hoverActive || len(v.hoverSegments) != 0 {
		t.Fatalf("dragging selection kept hover: %+v", v.hoverSegments)
	}
	v.pressed, v.moved = false, false
	v.updateHover(colsN, rowsN)
	if !v.hoverActive {
		t.Fatal("hover did not reactivate after drag state cleared")
	}
	if !v.ClearHover() || v.hoverActive || len(v.hoverSegments) != 0 {
		t.Fatal("ClearHover did not clear wrapped hover")
	}
	v.pointerIn = true
	v.updateHover(colsN, rowsN)
	if !v.hoverActive {
		t.Fatal("hover did not reactivate before CancelPointer")
	}
	v.CancelPointer()
	if v.hoverActive || len(v.hoverSegments) != 0 {
		t.Fatal("CancelPointer did not clear wrapped hover")
	}
	v.pointerIn = true
	v.pointerX = v.bounds.X + 6*v.cellW + 2
	v.pointerY = v.bounds.Y + v.cellH/2
	v.updateHover(colsN, rowsN)
	if !v.hoverActive {
		t.Fatal("hover did not reactivate before ClearScreen")
	}
	if !v.Session.ClearScreen() {
		t.Fatal("ClearScreen refused on main screen")
	}
	v.Session.Drain()
	v.updateHover(colsN, rowsN)
	if v.hoverActive || len(v.hoverSegments) != 0 {
		t.Fatalf("ClearScreen kept hover over removed link: %+v", v.hoverSegments)
	}
}
