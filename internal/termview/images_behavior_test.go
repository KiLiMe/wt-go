//go:build linux || darwin

package termview

import (
	"bytes"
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
	"vivaterm/internal/terminal/vt"
)

func TestInlineImageBudgetEvictsOldestAndRejectsOversize(t *testing.T) {
	empty := []byte("\x1b[1;1H")
	two := append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 4, 4, solidPixels(4, 4, 255, 0, 0, 255), ",C=1")...)
	two = append(two, []byte("\x1b[2;1H")...)
	two = append(two, kittyBytes(32, 8, 4, 4, solidPixels(4, 4, 0, 255, 0, 255), ",C=1")...)
	two = append(two, []byte("\x1b[3;1H")...)
	over := append([]byte("\x1b[4;1H"), kittyBytes(32, 9, 8, 8, solidPixels(8, 8, 0, 0, 255, 255), ",C=1")...)
	over = append(over, []byte("\x1b[5;1H")...)
	v := &View{FontSize: 15}
	s, win := openImageSessionAt(t, v, 400, 200, 1, empty, two, over)
	awaitImageText(t, s, win, "READY0")
	s.SetImageLimit(64)
	if err := s.Text("go\n", false); err != nil {
		t.Fatal(err)
	}
	awaitImageText(t, s, win, "READY1")
	images := win.Snapshot().Images
	if len(images) != 1 {
		t.Fatalf("after budget eviction images = %+v, want only the newer 4x4", images)
	}
	if got := screenRGB(win, int(images[0].Bounds.X+1), int(images[0].Bounds.Y+1)); got != [3]uint8{0, 255, 0} {
		t.Fatalf("surviving image pixel = %v, want green", got)
	}
	if len(v.imageCache) != 1 {
		t.Fatalf("cache after eviction: entries=%d, want 1", len(v.imageCache))
	}
	if err := s.Text("go\n", false); err != nil {
		t.Fatal(err)
	}
	awaitImageText(t, s, win, "READY2")
	if len(win.Snapshot().Images) != 1 {
		t.Fatalf("oversize image changed placements: %+v", win.Snapshot().Images)
	}
	if len(v.imageCache) != 1 {
		t.Fatalf("rejected image disturbed cache: entries=%d, want 1", len(v.imageCache))
	}
	for _, im := range win.Snapshot().Images {
		got := screenRGB(win, int(im.Bounds.X+1), int(im.Bounds.Y+1))
		if got == [3]uint8{0, 0, 255} {
			t.Fatal("rejected oversize image was drawn")
		}
	}
}

func TestInlineImageMultiPlacementSingleDecode(t *testing.T) {
	raw := append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 8, 8, solidPixels(8, 8, 255, 0, 0, 255), ",C=1,p=1")...)
	raw = append(raw, []byte("\x1b[2;1H\x1b_Ga=p,i=7,p=2,q=2,C=1\x1b\\")...)
	raw = append(raw, []byte("\x1b[3;1H")...)
	v := &View{FontSize: 15}
	s, win := openImageSessionAt(t, v, 400, 200, 1, raw)
	awaitImageText(t, s, win, "READY0")
	images := win.Snapshot().Images
	if len(images) != 2 {
		t.Fatalf("multi-placement images = %+v, want 2", images)
	}
	if images[0].Bitmap.ID != images[1].Bitmap.ID || images[0].Bitmap.ID == 0 {
		t.Fatalf("same image placements got ids %d and %d", images[0].Bitmap.ID, images[1].Bitmap.ID)
	}
	if v.imageBuilds != 1 || len(v.imageCache) != 1 {
		t.Fatalf("multi placement decoded %d times, cache=%d", v.imageBuilds, len(v.imageCache))
	}
	for i := 0; i < 3; i++ {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	if v.imageBuilds != 1 || len(v.imageCache) != 1 {
		t.Fatalf("multi placement rebuilt on static frames: builds=%d cache=%d", v.imageBuilds, len(v.imageCache))
	}
}

func TestInlineImageInvisiblePlacementKeepsVisibleCache(t *testing.T) {
	raw := append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 8, 8, solidPixels(8, 8, 255, 0, 0, 255), ",C=1,p=1")...)
	raw = append(raw, []byte("\x1b[8;1H\x1b_Ga=p,i=7,p=2,q=2,C=1\x1b\\")...)
	raw = append(raw, []byte("\x1b[9;1H"+strings.Repeat("y\r\n", 5)+"\x1b[1;1H")...)
	v := &View{FontSize: 15}
	s, win := openImageSessionAt(t, v, 400, 200, 1, raw)
	awaitImageText(t, s, win, "READY0")
	var visible, invisible bool
	s.Placements(func(pl vt.Placement) {
		if pl.ImageID == 7 {
			if pl.Visible {
				visible = true
			} else {
				invisible = true
			}
		}
	})
	if !visible || !invisible {
		t.Fatalf("placements visible=%v invisible=%v, want same image with one of each", visible, invisible)
	}
	images := win.Snapshot().Images
	if len(images) != 1 || images[0].Bitmap.Width != 8 {
		t.Fatalf("visible placements = %+v, want one visible image", images)
	}
	if v.imageBuilds != 1 || len(v.imageCache) != 1 {
		t.Fatalf("invisible placement disturbed cache: builds=%d cache=%d", v.imageBuilds, len(v.imageCache))
	}
	for i := 0; i < 3; i++ {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	if v.imageBuilds != 1 || len(v.imageCache) != 1 {
		t.Fatalf("invisible placement rebuilt cache: builds=%d cache=%d", v.imageBuilds, len(v.imageCache))
	}
}

func TestInlineImageAltScreenRestoresMain(t *testing.T) {
	mainRed := append([]byte("\x1b[2;1H"), kittyBytes(32, 7, 8, 8, solidPixels(8, 8, 255, 0, 0, 255), ",C=1,c=1,r=1")...)
	altGreen := append([]byte("\x1b[?1049h\x1b[2;1H"), kittyBytes(32, 8, 8, 8, solidPixels(8, 8, 0, 255, 0, 255), ",C=1,c=1,r=1")...)
	raw0 := append(mainRed, altGreen...)
	raw0 = append(raw0, []byte("\x1b[4;1H")...)
	raw1 := []byte("\x1b[?1049l\x1b[4;1H")
	v := &View{FontSize: 15}
	s, win := openImageSessionAt(t, v, 400, 200, 1, raw0, raw1)
	awaitImageText(t, s, win, "READY0")
	images := win.Snapshot().Images
	if len(images) != 1 {
		t.Fatalf("alt screen image = %+v, want green only", images)
	}
	if got := screenRGB(win, int(images[0].Bounds.X+2), int(images[0].Bounds.Y+2)); got != [3]uint8{0, 255, 0} {
		t.Fatalf("alt screen pixel = %v, want green", got)
	}
	if err := s.Text("go\n", false); err != nil {
		t.Fatal(err)
	}
	awaitImageText(t, s, win, "READY1")
	images = win.Snapshot().Images
	if len(images) != 1 {
		t.Fatalf("main screen image after alt screen = %+v, want red restored", images)
	}
	if got := screenRGB(win, int(images[0].Bounds.X+2), int(images[0].Bounds.Y+2)); got != [3]uint8{255, 0, 0} {
		t.Fatalf("restored main screen pixel = %v, want red", got)
	}
}

func TestInlineImageScrollbackViewportReveals(t *testing.T) {
	raw := append([]byte("\x1b[2;1H"), kittyBytes(32, 7, 8, 8, solidPixels(8, 8, 255, 0, 0, 255), ",C=1")...)
	raw = append(raw, []byte("\x1b[1;1H")...)
	for i := 0; i < 20; i++ {
		raw = append(raw, []byte("xxxxx\r\n")...)
	}
	v := &View{FontSize: 15}
	s, win := openImageSessionAt(t, v, 400, 200, 1, raw)
	awaitImageText(t, s, win, "xxxxx")
	if len(win.Snapshot().Images) != 0 || len(v.imageCache) != 0 {
		t.Fatalf("scrollback image still shown at bottom: images=%+v cache=%d", win.Snapshot().Images, len(v.imageCache))
	}
	found := false
	for i := 0; i < 30; i++ {
		s.Scroll(-1)
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if len(win.Snapshot().Images) > 0 {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("scrolling into scrollback did not reveal the image")
	}
	im := win.Snapshot().Images[0]
	if got := screenRGB(win, int(im.Bounds.X+2), int(im.Bounds.Y+2)); got != [3]uint8{255, 0, 0} {
		t.Fatalf("scrollback image pixel = %v, want red", got)
	}
	s.Scroll(100)
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if len(win.Snapshot().Images) != 0 || len(v.imageCache) != 0 {
		t.Fatalf("image stayed visible/cached after returning to bottom: images=%+v cache=%d", win.Snapshot().Images, len(v.imageCache))
	}
}

func TestInlineVirtualPlaceholderTextFindSelection(t *testing.T) {
	px := []byte{
		255, 0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255,
		0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255, 255,
	}
	const p = "\U0010EEEE"
	const row0 = "\u0305"
	var raw bytes.Buffer
	raw.WriteString("\x1b[1;1H")
	raw.Write(kittyBytes(32, 7, 4, 2, px, ",U=1,c=4,r=2"))
	raw.WriteString("\x1b[2;3H\x1b[38;5;7m" + p + row0 + row0 + strings.Repeat(p, 3))
	raw.WriteString("\x1b[0m\x1b[4;1H")
	v := &View{FontSize: 15}
	s, win := openImageSessionAt(t, v, 400, 200, 1, raw.Bytes())
	awaitImageText(t, s, win, "READY0")
	if !strings.Contains(s.Contents(), p+row0+row0) {
		t.Fatalf("contents missing placeholder cells: %q", s.Contents())
	}
	if err := s.Find(p); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var total int
	for {
		_, n, pending := s.Matches()
		total = n
		if !pending {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("find did not finish on placeholder cells")
		}
	}
	if total != 4 {
		t.Fatalf("find placeholder matches = %d, want 4", total)
	}
	s.NextMatch(false)
	// Search highlights do not write the terminal's selection: copy/selection
	// stay the user's own.
	if sel := s.Selection(); sel != "" {
		t.Fatalf("search left a terminal selection %q", sel)
	}
	if st := s.SearchStatus(); st.Total != 4 || st.Selected == 0 {
		t.Fatalf("search status = %+v, want 4 matches with a selection", st)
	}
	if spans := s.SearchSpans(50, 9); len(spans) == 0 {
		t.Fatal("placeholder search produced no viewport spans")
	}
	// Drag selection includes the placeholder rune and its combining marks.
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	y := b.Y + ch + ch/2
	x0 := b.X + 2*cw + cw/2
	x1 := b.X + 4*cw + cw/2
	if err := win.Move(x0, y); err != nil {
		t.Fatal(err)
	}
	if err := win.Press(x0, y); err != nil {
		t.Fatal(err)
	}
	if err := win.Move(x1, y); err != nil {
		t.Fatal(err)
	}
	if err := win.Release(x1, y); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	sel := s.Selection()
	if !strings.Contains(sel, p) || !strings.Contains(sel, row0) {
		t.Fatalf("drag selection = %q, want placeholder + combining mark", sel)
	}
	if len(win.Snapshot().Images) != 1 {
		t.Fatalf("selection changed virtual image draw: %+v", win.Snapshot().Images)
	}
}

func TestInlineImageHoverAboveTextImage(t *testing.T) {
	raw := []byte("\x1b[1;1Hhttps://example.com\x1b[1;1H")
	raw = append(raw, kittyBytes(32, 7, 2, 2, solidPixels(2, 2, 255, 0, 0, 255), ",C=1,z=0,c=8,r=1")...)
	raw = append(raw, []byte("\x1b[5;1H")...)
	v := &View{FontSize: 15, Links: LinkSettings{Open: true, URL: true, Hover: true}}
	s, win := openImageSessionAt(t, v, 400, 200, 1, raw, []byte("\x1b[5;1H"))
	awaitImageText(t, s, win, "READY0")
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: v.bounds.X + 2*v.cellW + v.cellW/2, Y: v.bounds.Y + v.cellH/2})
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if !v.hoverActive {
		t.Fatal("hover not active over link under above-text image")
	}
	x := int(v.bounds.X + 2*v.cellW + v.cellW/2)
	if got := screenRGB(win, x, int(v.bounds.Y+v.cellH/2)); !isRedPixel(got) {
		t.Fatalf("above-text image pixel = %v, want red under hover", got)
	}
	got := screenRGB(win, x, int(v.bounds.Y+v.cellH-2))
	want := [3]uint8{0x4d, 0xa6, 0xff}
	if got != want {
		t.Fatalf("hover underline pixel = %v, want %v above above-text image", got, want)
	}
}

func openBlockCursorFixture(t *testing.T, withImage bool) (*terminal.Session, *headless.Session, *View) {
	t.Helper()
	dir := t.TempDir()
	b0 := []byte("\x1b[1;1Habc\x1b[1;2H")
	if withImage {
		b0 = append(b0, kittyBytes(32, 7, 8, 8, solidPixels(8, 8, 255, 0, 0, 255), ",C=1,c=1,r=1,z=0")...)
	}
	b0 = append(b0, []byte("\x1b[5;1H")...)
	b1 := []byte("MARK\x1b[1;2H")
	f0 := filepath.Join(dir, "b0.bin")
	f1 := filepath.Join(dir, "b1.bin")
	if err := os.WriteFile(f0, b0, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f1, b1, 0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "run.sh")
	body := "#!/bin/sh\ncat " + imageShellQuote(f0) + "\nprintf 'READY\\n'\nread _\ncat " + imageShellQuote(f1) + "\nread _\n"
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
	v := &View{Session: s, FontSize: 15}
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	if err := win.Resize(400, 200); err != nil {
		t.Fatal(err)
	}
	await := func(marker string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !strings.Contains(s.Contents(), marker) {
			if err := win.Frame(); err != nil {
				t.Fatal(err)
			}
			if time.Now().After(deadline) {
				t.Fatalf("timeout waiting for %q; screen %q", marker, s.Contents())
			}
			time.Sleep(time.Millisecond)
		}
	}
	await("READY")
	if err := s.Text("go\n", false); err != nil {
		t.Fatal(err)
	}
	await("MARK")
	s.SetCursor("block", false)
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	return s, win, v
}

func TestInlineImageBlockCursorBelowAboveTextImage(t *testing.T) {
	_, win, v := openBlockCursorFixture(t, true)
	// The block cursor fill is below the above-text image, so the image's red
	// fully covers the cursor cell.
	x := v.bounds.X + v.cellW + v.cellW/2
	y := v.bounds.Y + v.cellH/2
	if got := screenRGB(win, int(x), int(y)); got != [3]uint8{255, 0, 0} {
		t.Fatalf("block cursor cell pixel = %v, want pure red covered by z=0 image", got)
	}
	if len(win.Snapshot().Images) != 1 {
		t.Fatalf("block cursor test image = %+v", win.Snapshot().Images)
	}

	// Without an image, the block cursor still paints its solid fill behind
	// the cell text (no translucent .65 overlay).
	_, win2, v2 := openBlockCursorFixture(t, false)
	if len(win2.Snapshot().Images) != 0 {
		t.Fatalf("no-image cursor fixture drew images: %+v", win2.Snapshot().Images)
	}
	cellX, cellY := int(v2.bounds.X+v2.cellW+1), int(v2.bounds.Y+1)
	if got := screenRGB(win2, cellX, cellY); got != [3]uint8{220, 222, 228} {
		t.Fatalf("no-image block cursor fill = %v, want solid terminal foreground", got)
	}
}
