//go:build linux || darwin

package termview

import (
	"errors"
	"image"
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
	"vivaterm/internal/terminal/vt"
)

func testRGB(img image.Image, x, y int) [3]uint8 {
	r, g, b, _ := img.At(x, y).RGBA()
	return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
}

func countIn(img image.Image, b gfx.Rect, pred func([3]uint8) bool) (n int, minY, maxY int) {
	minY, maxY = 1<<30, -1
	for y := int(b.Y); y < int(b.Y+b.Height); y++ {
		for x := int(b.X); x < int(b.X+b.Width); x++ {
			if pred(testRGB(img, x, y)) {
				n++
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	return n, minY, maxY
}

func TestFaintOverlineUnderlineAndStrike(t *testing.T) {
	v := &View{Background: 0x000000, FontSize: 15}
	s, win := openImageSessionAt(t, v, 400, 200, 1, []byte(
		"\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;255;255;255m\x1b[58;2;255;0;0m█\x1b[2m█"+
			"\x1b[3;1H\x1b[0m\x1b[48;2;0;0;0m\x1b[53m\x1b[38;2;255;0;0m   "+
			"\x1b[0m\x1b[48;2;0;0;0m\x1b[9m\x1b[38;2;0;255;0m   "))
	awaitImageText(t, s, win, "READY0")
	win.Frame()
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	normal, _, _ := countIn(img, gfx.Rect{X: b.X + 1, Y: b.Y + 1, Width: cw - 2, Height: ch - 2}, func(c [3]uint8) bool {
		return c[0] > 220 && c[1] > 220 && c[2] > 220
	})
	faint, _, _ := countIn(img, gfx.Rect{X: b.X + cw + 1, Y: b.Y + 1, Width: cw - 2, Height: ch - 2}, func(c [3]uint8) bool {
		return c[0] > 90 && c[0] < 180 && c[1] > 90 && c[1] < 180 && c[2] > 90 && c[2] < 180
	})
	if normal == 0 || faint == 0 {
		t.Fatalf("faint pixels normal=%d faint=%d", normal, faint)
	}
	// Overline on row 2 is red at the top; strikethrough on row 2 is green
	// around the middle.
	row2 := gfx.Rect{X: b.X, Y: b.Y + 2*ch, Width: cw * 3, Height: ch}
	over, _, _ := countIn(img, gfx.Rect{X: row2.X, Y: row2.Y, Width: row2.Width, Height: 3}, func(c [3]uint8) bool {
		return c[0] > 180 && c[1] < 60 && c[2] < 60
	})
	strike, _, _ := countIn(img, gfx.Rect{X: row2.X + cw*3, Y: row2.Y + ch/2 - 3, Width: cw * 3, Height: 7}, func(c [3]uint8) bool {
		return c[1] > 180 && c[0] < 60 && c[2] < 60
	})
	if over == 0 || strike == 0 {
		t.Fatalf("overline=%d strike=%d", over, strike)
	}
}

func TestUnderlineKindsAndColor(t *testing.T) {
	measure := func(sgr string) (count, minY, maxY int) {
		t.Helper()
		v := &View{Background: 0x000000, FontSize: 15}
		raw := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;255;255;255m\x1b[58;2;255;0;0m" + sgr + "   "
		s, win := openImageSessionAt(t, v, 400, 200, 1, []byte(raw))
		awaitImageText(t, s, win, "READY0")
		win.Frame()
		b := v.InnerBounds()
		cw, ch := v.CellSize()
		img, err := win.Image()
		if err != nil {
			t.Fatal(err)
		}
		return countIn(img, gfx.Rect{X: b.X, Y: b.Y, Width: cw * 3, Height: ch}, func(c [3]uint8) bool {
			return c[0] > 180 && c[1] < 70 && c[2] < 70
		})
	}
	single, smin, smax := measure("\x1b[4:1m")
	if single == 0 {
		t.Fatal("single underline not drawn")
	}
	double, _, _ := measure("\x1b[4:2m")
	dotted, _, _ := measure("\x1b[4:4m")
	dashed, _, _ := measure("\x1b[4:5m")
	curly, cmin, cmax := measure("\x1b[4:3m")
	if double <= single || dotted >= single || dashed >= single || curly == 0 {
		t.Fatalf("underline counts single=%d double=%d dotted=%d dashed=%d curly=%d", single, double, dotted, dashed, curly)
	}
	if cmax-cmin <= smax-smin {
		t.Fatalf("curly vertical span %d..%d not taller than single %d..%d", cmin, cmax, smin, smax)
	}
}

func TestShapeSkipsMinimumContrast(t *testing.T) {
	v := &View{Background: 0x000000, FontSize: 15, MinimumContrast: 7}
	raw := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;128;128;128m█\ue0b0"
	s, win := openImageSessionAt(t, v, 400, 200, 1, []byte(raw))
	awaitImageText(t, s, win, "READY0")
	win.Frame()
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	got := testRGB(img, int(b.X+cw/2), int(b.Y+ch/2))
	if got[0] < 120 || got[0] > 136 || got[1] < 120 || got[1] > 136 {
		t.Fatalf("shape color under minimum contrast = %v, want unchanged gray 128", got)
	}
	// Normal text with minimum contrast still changes: a gray glyph on black
	// is brightened toward white.
	v2 := &View{Background: 0x000000, FontSize: 15, MinimumContrast: 7}
	raw2 := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;128;128;128mMMMM"
	s2, win2 := openImageSessionAt(t, v2, 400, 200, 1, []byte(raw2))
	awaitImageText(t, s2, win2, "READY0")
	win2.Frame()
	b2 := v2.InnerBounds()
	img2, _ := win2.Image()
	_, _, _ = b2, cw, ch
	maxC := uint8(0)
	for y := int(b2.Y); y < int(b2.Y+v2.cellH); y++ {
		for x := int(b2.X); x < int(b2.X+4*v2.cellW); x++ {
			if c := testRGB(img2, x, y); c[0] > maxC {
				maxC = c[0]
			}
		}
	}
	if maxC < 140 {
		t.Fatalf("normal text max brightness = %d, want contrast-adjusted bright text", maxC)
	}
}

func TestPowerlineGeometryAtCellHeights(t *testing.T) {
	runes := []rune{0xe0b0, 0xe0b1, 0xe0b2, 0xe0b3, 0xe0b4, 0xe0b5, 0xe0b6, 0xe0b7}
	for _, lh := range []float32{1, 1.6} {
		counts := map[rune]int{}
		for _, r := range runes {
			v := &View{Background: 0x000000, FontSize: 15, LineHeight: lh}
			raw := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;255;0;0m" + string(r)
			s, win := openImageSessionAt(t, v, 300, 160, 1, []byte(raw))
			awaitImageText(t, s, win, "READY0")
			win.Frame()
			b := v.InnerBounds()
			cw, ch := v.CellSize()
			img, err := win.Image()
			if err != nil {
				t.Fatal(err)
			}
			red := func(c [3]uint8) bool { return c[0] > 180 && c[1] < 70 && c[2] < 70 }
			n, minY, maxY := countIn(img, gfx.Rect{X: b.X, Y: b.Y, Width: cw, Height: ch}, red)
			if n == 0 {
				t.Fatalf("lineHeight %.1f rune %U drew nothing", lh, r)
			}
			counts[r] = n
			if r == 0xe0b0 || r == 0xe0b2 {
				if minY > int(b.Y+1) || maxY < int(b.Y+ch-2) {
					t.Fatalf("lineHeight %.1f rune %U spans rows %d..%d, want full cell %d..%d", lh, r, minY, maxY, int(b.Y), int(b.Y+ch-1))
				}
			}
		}
		for _, pair := range [][2]rune{{0xe0b0, 0xe0b1}, {0xe0b2, 0xe0b3}, {0xe0b4, 0xe0b5}, {0xe0b6, 0xe0b7}} {
			if counts[pair[0]] <= counts[pair[1]] {
				t.Fatalf("lineHeight %.1f filled %U pixels=%d not more than outline %U=%d", lh, pair[0], counts[pair[0]], pair[1], counts[pair[1]])
			}
		}
	}
	// Two adjacent separators meet without a gap at their shared border.
	v := &View{Background: 0x000000, FontSize: 15}
	raw := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;255;0;0m\ue0b0\ue0b0"
	sess, win := openImageSessionAt(t, v, 300, 160, 1, []byte(raw))
	awaitImageText(t, sess, win, "READY0")
	win.Frame()
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	img, _ := win.Image()
	if got := testRGB(img, int(b.X+cw-1), int(b.Y+ch/2)); got[0] < 70 || got[1] > 70 {
		t.Fatalf("left cell tip = %v, want red", got)
	}
	if got := testRGB(img, int(b.X+cw), int(b.Y+ch/2)); got[0] < 80 || got[1] > 70 {
		t.Fatalf("seam center pixel = %v, want no black gap", got)
	}
	if got := testRGB(img, int(b.X+cw+1), int(b.Y+ch/2)); got[0] < 70 || got[1] > 70 {
		t.Fatalf("right cell edge = %v, want red", got)
	}
}

func TestRowRunsCacheIdentityAndWideCells(t *testing.T) {
	v := &View{Background: 0x000000, FontSize: 15}
	raw := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;255;255;255mabc\x1b[38;2;255;0;0mdef\r\nA中B👍🏽C"
	s, win := openImageSessionAt(t, v, 400, 200, 1, []byte(raw))
	awaitImageText(t, s, win, "READY0")
	win.Frame()
	snap := win.Snapshot()
	var row *gfx.Text
	for i := range snap.Texts {
		if strings.Contains(snap.Texts[i].Value, "abcdef") {
			row = &snap.Texts[i]
			break
		}
	}
	if row == nil {
		t.Fatalf("row LabelRuns text not found in snapshot: %+v", snap.Texts)
	}
	if row.Identity.Owner == 0 || row.Identity.Owner != v.textOwner || row.Identity.Item == 0 {
		t.Fatalf("row identity = %+v, want stable nonzero item", row.Identity)
	}
	runs := snap.TextRuns(*row)
	if len(runs) < 2 || runs[0].Column != 0 || runs[1].Column != 3 {
		t.Fatalf("row runs = %+v, want two colored runs", runs)
	}
	ident := row.Identity
	builds := v.textBuilds
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if v.textBuilds != builds {
		t.Fatalf("unchanged row rebuilt: %d -> %d", builds, v.textBuilds)
	}
	for _, t2 := range win.Snapshot().Texts {
		if strings.Contains(t2.Value, "abcdef") && t2.Identity != ident {
			t.Fatalf("row identity changed across frames: %+v -> %+v", ident, t2.Identity)
		}
	}
	// Wide characters and grapheme clusters keep their cells and each has its
	// own run.
	var wide *gfx.Text
	for i := range snap.Texts {
		if strings.Contains(snap.Texts[i].Value, "中") {
			wide = &snap.Texts[i]
			break
		}
	}
	if wide == nil {
		t.Fatalf("wide row not found: %+v", snap.Texts)
	}
	wruns := snap.TextRuns(*wide)
	foundWide := false
	for _, r := range wruns {
		if r.Cells == 2 && r.Column > 0 {
			foundWide = true
		}
	}
	if !foundWide {
		t.Fatalf("wide/grapheme runs missing a 2-cell run: %+v", wruns)
	}
	// Changing contrast invalidates the row cache and changes the row.
	v.MinimumContrast = 7
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if v.textBuilds <= builds {
		t.Fatal("contrast change did not invalidate row cache")
	}
	invalidates := func(name string, change func()) {
		t.Helper()
		before := v.textBuilds
		change()
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if v.textBuilds <= before {
			t.Fatalf("%s did not invalidate row cache", name)
		}
	}
	invalidates("line height", func() { v.LineHeight = 1.4 })
	invalidates("font size", func() { v.FontSize = 17 })
	invalidates("font weight", func() { v.Weight = 700 })
	invalidates("font face", func() { v.Face = gfx.MonoClassic })
	invalidates("selection color", func() { v.Selection = 0x00ffff })
	s.SetCursor("block", false)
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	beforeCursor := v.textBuilds
	s.SetCursor("bar", false)
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if v.textBuilds <= beforeCursor {
		t.Fatal("cursor style change did not invalidate row cache")
	}
	beforeSearch := v.textBuilds
	if err := s.Find("abc"); err != nil {
		t.Fatal(err)
	}
	finishSearch(t, s, win)
	if v.textBuilds <= beforeSearch {
		t.Fatal("search span did not invalidate row cache")
	}
	_ = ident
}

func TestTextIdentityUniqueAcrossViewsAndFallback(t *testing.T) {
	v1, v2 := &View{}, &View{}
	o1, o2 := v1.textIdentityOwner(), v2.textIdentityOwner()
	if o1 == 0 || o2 == 0 || o1 == o2 {
		t.Fatalf("view owners = %d, %d; want distinct nonzero", o1, o2)
	}
	seen := make(map[uint64]struct{})
	a := textIdentityItem(42, 0, seen)
	b := textIdentityItem(42, 1, seen)
	if a == 0 || b == 0 || a == b {
		t.Fatalf("colliding items = %d, %d; want distinct nonzero", a, b)
	}
	z1 := textIdentityItem(0, 0, seen)
	z2 := textIdentityItem(0, 0, seen)
	if z1 == 0 || z2 == 0 || z1 == z2 {
		t.Fatalf("fallback items = %d, %d; want distinct nonzero", z1, z2)
	}
}

func selectColumns(s *terminal.Session, v *View, x0, x1, row int) {
	_ = s.Pointer(vt.MousePress, vt.ButtonLeft, 0, float32(x0)*v.cellW+1, float32(row)*v.cellH+v.cellH/2)
	_ = s.Pointer(vt.MouseMotion, vt.ButtonNone, 0, float32(x1)*v.cellW+v.cellW-1, float32(row)*v.cellH+v.cellH/2)
	_ = s.Pointer(vt.MouseRelease, vt.ButtonLeft, 0, float32(x1)*v.cellW+v.cellW-1, float32(row)*v.cellH+v.cellH/2)
}

func TestSelectionIsPerColumn(t *testing.T) {
	v := &View{Background: 0x000000, FontSize: 15, Selection: 0x00ffff, MinimumContrast: 7}
	raw := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;128;128;128m███"
	s, win := openImageSessionAt(t, v, 400, 200, 1, []byte(raw))
	awaitImageText(t, s, win, "READY0")
	selectColumns(s, v, 1, 2, 0)
	win.Frame()
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	out := testRGB(img, int(b.X+cw/2), int(b.Y+ch/2))
	if out[0] < 120 || out[0] > 136 {
		t.Fatalf("unselected shape pixel = %v, want shape color 128 (skip contrast)", out)
	}
	for _, col := range []int{1, 2} {
		got := testRGB(img, int(b.X+float32(col)*cw+cw/2), int(b.Y+ch/2))
		if got[0] < 250 || got[1] < 250 || got[2] < 250 {
			t.Fatalf("selected column %d shape pixel = %v, want selection white", col, got)
		}
	}
}

func TestFaintContrastSelectionSearchCursorOrder(t *testing.T) {
	// Faint + contrast on ordinary glyph: contrast first, then 50% alpha.
	v := &View{Background: 0x000000, FontSize: 15, MinimumContrast: 7}
	raw := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;128;128;128m\x1b[2mMMMM"
	s, win := openImageSessionAt(t, v, 400, 200, 1, []byte(raw))
	awaitImageText(t, s, win, "READY0")
	win.Frame()
	b := v.InnerBounds()
	img, _ := win.Image()
	maxC := uint8(0)
	for y := int(b.Y); y < int(b.Y+v.cellH); y++ {
		for x := int(b.X); x < int(b.X+4*v.cellW); x++ {
			if c := testRGB(img, x, y); c[0] > maxC {
				maxC = c[0]
			}
		}
	}
	if maxC < 65 || maxC > 110 {
		t.Fatalf("faint+contrast max brightness = %d, want contrast(128) then 50%% alpha (~75)", maxC)
	}

	// Faint + search: search text color (black) is applied after Faint and is
	// opaque; the block shape is black on the yellow highlight.
	v2 := &View{Background: 0x000000, FontSize: 15, MinimumContrast: 7}
	raw2 := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;255;255;255m\x1b[2m██"
	s2, win2 := openImageSessionAt(t, v2, 400, 200, 1, []byte(raw2))
	awaitImageText(t, s2, win2, "READY0")
	if err := s2.Find("██"); err != nil {
		t.Fatal(err)
	}
	finishSearch(t, s2, win2)
	win2.Frame()
	b2 := v2.InnerBounds()
	img2, _ := win2.Image()
	if got := testRGB(img2, int(b2.X+v2.cellW/2), int(b2.Y+v2.cellH/2)); got[0] > 20 || got[1] > 20 || got[2] > 20 {
		t.Fatalf("faint+search block pixel = %v, want opaque search text black", got)
	}

	// Faint + selection: selection overlay is opaque white.
	v3 := &View{Background: 0x000000, FontSize: 15, Selection: 0x00ffff}
	raw3 := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;255;255;255m\x1b[2m██"
	s3, win3 := openImageSessionAt(t, v3, 400, 200, 1, []byte(raw3))
	awaitImageText(t, s3, win3, "READY0")
	selectColumns(s3, v3, 0, 1, 0)
	win3.Frame()
	b3 := v3.InnerBounds()
	img3, _ := win3.Image()
	if got := testRGB(img3, int(b3.X+v3.cellW/2), int(b3.Y+v3.cellH/2)); got[0] < 250 || got[1] < 250 || got[2] < 250 {
		t.Fatalf("faint+selection block pixel = %v, want opaque selection white", got)
	}
}

func TestShapeDecorationsUseContrastColor(t *testing.T) {
	v := &View{Background: 0x000000, FontSize: 15, MinimumContrast: 7}
	raw := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;128;128;128m\x1b[53m█"
	s, win := openImageSessionAt(t, v, 400, 200, 1, []byte(raw))
	awaitImageText(t, s, win, "READY0")
	win.Frame()
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	img, _ := win.Image()
	body := testRGB(img, int(b.X+cw/2), int(b.Y+ch/2))
	if body[0] < 120 || body[0] > 136 {
		t.Fatalf("shape body = %v, want unchanged 128", body)
	}
	over, _, _ := countIn(img, gfx.Rect{X: b.X, Y: b.Y, Width: cw, Height: 3}, func(c [3]uint8) bool {
		return c[0] > 140 && c[0] < 160
	})
	if over == 0 {
		t.Fatalf("overline on shape = %v at top, want contrast-adjusted color ~149", testRGB(img, int(b.X+cw/2), int(b.Y)))
	}
}

func TestFaintBlockCursorOpaqueTextColor(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "run.sh")
	body := "#!/bin/sh\nprintf '\\033[1;1H\\033[48;2;0;0;0m\\033[38;2;255;255;255m\\033[2m█\\033[1;1H'\nsleep 1\n"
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
	s.SetCursor("block", false)
	v := &View{Session: s, FontSize: 15, Background: 0x000000, MinimumContrast: 7}
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(s.Contents(), "█") {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("block not drawn: %q", s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
	win.Frame()
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	img, _ := win.Image()
	if got := testRGB(img, int(b.X+cw/2), int(b.Y+ch/2)); got[0] > 50 || got[1] > 50 || got[2] > 50 {
		t.Fatalf("faint block cursor glyph = %v, want opaque cursor text color", got)
	}
}

func TestUnderlineOverriddenBySelectionAndSearch(t *testing.T) {
	v := &View{Background: 0x000000, FontSize: 15, Selection: 0x00ffff}
	raw := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[58;2;0;255;0m\x1b[4m   "
	s, win := openImageSessionAt(t, v, 400, 200, 1, []byte(raw))
	awaitImageText(t, s, win, "READY0")
	selectColumns(s, v, 0, 1, 0)
	win.Frame()
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	img, _ := win.Image()
	// Selected columns' underline is selection white; unselected keeps explicit green.
	white, _, _ := countIn(img, gfx.Rect{X: b.X, Y: b.Y, Width: cw * 2, Height: ch}, func(c [3]uint8) bool {
		return c[0] > 240 && c[1] > 240 && c[2] > 240
	})
	green, _, _ := countIn(img, gfx.Rect{X: b.X + cw*2, Y: b.Y, Width: cw, Height: ch}, func(c [3]uint8) bool {
		return c[1] > 240 && c[0] < 20 && c[2] < 20
	})
	if white == 0 || green == 0 {
		t.Fatalf("underline selection white=%d unselected green=%d", white, green)
	}

	// Search match overrides an explicit underline color with the search text
	// color after Faint/contrast, as in the legacy pick(with over).
	v2 := &View{Background: 0x000000, FontSize: 15}
	raw2 := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;255;255;255m\x1b[58;2;0;255;0m\x1b[4mA"
	s2, win2 := openImageSessionAt(t, v2, 400, 200, 1, []byte(raw2))
	awaitImageText(t, s2, win2, "READY0")
	if err := s2.Find("A"); err != nil {
		t.Fatal(err)
	}
	finishSearch(t, s2, win2)
	win2.Frame()
	b2 := v2.InnerBounds()
	img2, _ := win2.Image()
	green2, _, _ := countIn(img2, gfx.Rect{X: b2.X, Y: b2.Y, Width: v2.cellW, Height: v2.cellH}, func(c [3]uint8) bool {
		return c[1] > 240 && c[0] < 20 && c[2] < 20
	})
	dark, _, _ := countIn(img2, gfx.Rect{X: b2.X, Y: b2.Y + v2.cellH - 4, Width: v2.cellW, Height: 4}, func(c [3]uint8) bool {
		return c[0] < 30 && c[1] < 30 && c[2] < 30
	})
	if green2 != 0 || dark == 0 {
		t.Fatalf("search underline explicit green=%d dark=%d, want search text color override", green2, dark)
	}
}

func TestShapeStrikeUsesContrastColor(t *testing.T) {
	v := &View{Background: 0x000000, FontSize: 15, MinimumContrast: 7}
	raw := "\x1b[1;1H\x1b[48;2;0;0;0m\x1b[38;2;128;128;128m\x1b[9m█"
	s, win := openImageSessionAt(t, v, 400, 200, 1, []byte(raw))
	awaitImageText(t, s, win, "READY0")
	win.Frame()
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	img, _ := win.Image()
	if body := testRGB(img, int(b.X+cw/2), int(b.Y+1)); body[0] < 120 || body[0] > 136 {
		t.Fatalf("shape body = %v, want unchanged 128", body)
	}
	strike, _, _ := countIn(img, gfx.Rect{X: b.X, Y: b.Y + ch/2 - 4, Width: cw, Height: 9}, func(c [3]uint8) bool {
		return c[0] > 140 && c[0] < 160
	})
	if strike == 0 {
		t.Fatal("strikethrough on shape did not use the contrast-adjusted decoration color")
	}
}

func TestMultiPaneTextIdentitiesUnique(t *testing.T) {
	mk := func(text string) (*terminal.Session, *View) {
		t.Helper()
		s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"-c", "printf '" + text + "\\r\\n'; cat"}}, func() {})
		if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
			t.Skip(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		return s, &View{Session: s, FontSize: 15, Background: 0x000000}
	}
	s1, v1 := mk("paneone")
	s2, v2 := mk("panetwo")
	var inv app.Invalidator
	win, err := headless.Open(app.Config{
		Width: 500, Height: 200, Invalidator: &inv,
		Paint: func(c *gfx.Canvas, size gfx.Size) {
			c.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGB(0, 0, 0))
			v1.Paint(c, gfx.Rect{Width: 250, Height: 200}, true)
			v2.Paint(c, gfx.Rect{X: 250, Width: 250, Height: 200}, true)
		},
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	deadline := time.Now().Add(5 * time.Second)
	for {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(s1.Contents(), "paneone") && strings.Contains(s2.Contents(), "panetwo") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("panes did not start")
		}
		time.Sleep(time.Millisecond)
	}
	snap := win.Snapshot()
	seen := make(map[gfx.TextIdentity]bool)
	var owner1, owner2 uint32
	for _, tx := range snap.Texts {
		switch {
		case strings.Contains(tx.Value, "paneone"):
			owner1 = tx.Identity.Owner
		case strings.Contains(tx.Value, "panetwo"):
			owner2 = tx.Identity.Owner
		}
		if tx.Identity.Owner != 0 {
			if seen[tx.Identity] {
				t.Fatalf("duplicate text identity across panes: %+v", tx.Identity)
			}
			seen[tx.Identity] = true
		}
	}
	if owner1 == 0 || owner2 == 0 || owner1 == owner2 {
		t.Fatalf("pane owners = %d/%d, want distinct nonzero", owner1, owner2)
	}
}
