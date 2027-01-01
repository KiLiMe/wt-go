//go:build linux || darwin

package termview

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	imagecolor "image/color"
	"image/png"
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

func imageShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func kittyBytes(format int, id, w, h int, px []byte, keys string) []byte {
	return []byte(fmt.Sprintf("\x1b_Ga=T,f=%d,s=%d,v=%d,i=%d,q=2%s;%s\x1b\\",
		format, w, h, id, keys, base64.StdEncoding.EncodeToString(px)))
}

func solidPixels(w, h int, r, g, b, a byte) []byte {
	px := make([]byte, 4*w*h)
	for i := 0; i < w*h; i++ {
		px[4*i], px[4*i+1], px[4*i+2], px[4*i+3] = r, g, b, a
	}
	return px
}

// openImageSession starts a shell that writes raw bytes and then waits for
// input; feed returns another batch after a read line.
func openImageSession(t *testing.T, v *View, batches ...[]byte) (*terminal.Session, *headless.Session) {
	t.Helper()
	return openImageSessionAt(t, v, 400, 200, 1, batches...)
}

func openImageSessionAt(t *testing.T, v *View, width, height int, scale float64, batches ...[]byte) (*terminal.Session, *headless.Session) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n"
	for i, b := range batches {
		p := filepath.Join(dir, fmt.Sprintf("b%d.bin", i))
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		script += "cat " + imageShellQuote(p) + "\n"
		script += fmt.Sprintf("printf 'READY%d\\n'\n", i)
		if i != len(batches)-1 {
			script += "read _\n"
		}
	}
	path := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", path}}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	v.Session = s
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: scale})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	if err := win.Resize(width, height); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	return s, win
}

func awaitImageText(t *testing.T, s *terminal.Session, win *headless.Session, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if strings.Contains(s.Contents(), want) {
			if err := win.Frame(); err != nil {
				t.Fatal(err)
			}
			return
		}
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %q; screen %q", want, s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
}

func screenRGB(win *headless.Session, x, y int) [3]uint8 {
	img, err := win.Image()
	if err != nil {
		panic(err)
	}
	c := img.RGBAAt(x, y)
	return [3]uint8{c.R, c.G, c.B}
}

func TestDecodeImageFormatsPremultipliedBGRA(t *testing.T) {
	rgb, ok := decodeImage(vt.Image{Width: 1, Height: 1, Format: vt.ImageRGB, Pixels: []byte{10, 20, 30}})
	if !ok || !bytes.Equal(rgb.Pix, []byte{30, 20, 10, 255}) {
		t.Fatalf("RGB = %v ok=%v", rgb.Pix, ok)
	}
	rgba, ok := decodeImage(vt.Image{Width: 1, Height: 1, Format: vt.ImageRGBA, Pixels: []byte{200, 100, 50, 128}})
	if !ok || len(rgba.Pix) != 4 || rgba.Pix[3] != 128 {
		t.Fatalf("RGBA = %v ok=%v", rgba.Pix, ok)
	}
	// 200*128/255 ~= 100; 100*128/255 ~= 50; 50*128/255 ~= 25 in BGRA.
	if absInt(int(rgba.Pix[0])-25) > 1 || absInt(int(rgba.Pix[1])-50) > 1 || absInt(int(rgba.Pix[2])-100) > 1 {
		t.Fatalf("RGBA premultiplied BGRA = %v", rgba.Pix)
	}
	ga, ok := decodeImage(vt.Image{Width: 1, Height: 1, Format: vt.ImageGrayAlpha, Pixels: []byte{255, 128}})
	if !ok || absInt(int(ga.Pix[0])-128) > 1 || ga.Pix[1] != ga.Pix[0] || ga.Pix[2] != ga.Pix[0] || ga.Pix[3] != 128 {
		t.Fatalf("GrayAlpha = %v ok=%v", ga.Pix, ok)
	}
	gray, ok := decodeImage(vt.Image{Width: 1, Height: 1, Format: vt.ImageGray, Pixels: []byte{77}})
	if !ok || !bytes.Equal(gray.Pix, []byte{77, 77, 77, 255}) {
		t.Fatalf("Gray = %v ok=%v", gray.Pix, ok)
	}
	if _, ok := decodeImage(vt.Image{Width: 0, Height: 1, Format: vt.ImageRGBA}); ok {
		t.Fatal("zero-size image decoded")
	}
	if _, ok := decodeImage(vt.Image{Width: 1, Height: 1, Format: 99}); ok {
		t.Fatal("unknown format decoded")
	}
}

func TestInlineImageShowsAtPlacementAndCaches(t *testing.T) {
	w0, h0 := 16, 32
	// The protocol pixel size is matched to two cells after the first frame
	// measures the default view; using a generous image and C=1 covers both.
	raw := append([]byte("\x1b[2;3H"), kittyBytes(32, 7, w0, h0, solidPixels(w0, h0, 255, 0, 0, 255), ",C=1")...)
	v := &View{FontSize: 15}
	s, win := openImageSession(t, v, raw)
	awaitImageText(t, s, win, "READY0")
	if len(win.Snapshot().Images) != 1 {
		t.Fatalf("snapshot images = %+v", win.Snapshot().Images)
	}
	img := win.Snapshot().Images[0]
	if img.Bounds.Width != float32(w0) || img.Bounds.Height != float32(h0) {
		t.Fatalf("placement bounds = %+v, want %dx%d", img.Bounds, w0, h0)
	}
	if img.Bitmap.Width != w0 || img.Bitmap.Height != h0 || img.Bitmap.Stride != w0*4 {
		t.Fatalf("bitmap = %+v", img.Bitmap)
	}
	if got := screenRGB(win, int(img.Bounds.X+4), int(img.Bounds.Y+4)); got != [3]uint8{255, 0, 0} {
		t.Fatalf("image pixel = %v, want red", got)
	}
	// Repeated frames reuse the cached bitmap and build nothing again.
	builds := v.imageBuilds
	if builds != 1 {
		t.Fatalf("image builds = %d, want 1", builds)
	}
	id := img.Bitmap.ID
	for i := 0; i < 4; i++ {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	if v.imageBuilds != 1 || len(v.imageCache) != 1 {
		t.Fatalf("cache rebuilt on identical frames: builds=%d cache=%d", v.imageBuilds, len(v.imageCache))
	}
	if got := win.Snapshot().Images[0].Bitmap.ID; got != id {
		t.Fatalf("bitmap id changed across frames: %d -> %d", id, got)
	}
	// Placement grid geometry follows the cell size.
	if got := img.Bounds.X; absInt(int(got-(v.bounds.X+2*v.cellW))) > 1 {
		t.Fatalf("image x = %v, want col 2 at %v", got, v.bounds.X+2*v.cellW)
	}
	if got := img.Bounds.Y; absInt(int(got-(v.bounds.Y+v.cellH))) > 1 {
		t.Fatalf("image y = %v, want row 1 at %v", got, v.bounds.Y+v.cellH)
	}
}

func TestInlineImageDeleteAndUpdateEvictsCache(t *testing.T) {
	raw := append([]byte("\x1b[2;3H"), kittyBytes(32, 7, 8, 16, solidPixels(8, 16, 255, 0, 0, 255), ",C=1")...)
	again := append([]byte("\x1b[2;3H"), kittyBytes(32, 7, 8, 16, solidPixels(8, 16, 0, 255, 0, 255), ",C=1")...)
	del := []byte("\x1b_Ga=d,d=I,i=7,q=2\x1b\\")
	v := &View{FontSize: 15}
	s, win := openImageSession(t, v, raw, again, del)
	awaitImageText(t, s, win, "READY0")
	if len(win.Snapshot().Images) != 1 || v.imageBuilds != 1 {
		t.Fatalf("initial image missing: %+v builds=%d", win.Snapshot().Images, v.imageBuilds)
	}
	firstID := win.Snapshot().Images[0].Bitmap.ID
	s.Text("\n", false)
	awaitImageText(t, s, win, "READY1")
	if v.imageBuilds != 2 {
		t.Fatalf("generation replacement builds = %d, want 2", v.imageBuilds)
	}
	img := win.Snapshot().Images[0]
	if img.Bitmap.ID == firstID {
		t.Fatal("replacement reused old bitmap id")
	}
	if got := screenRGB(win, int(img.Bounds.X+2), int(img.Bounds.Y+2)); got != [3]uint8{0, 255, 0} {
		t.Fatalf("updated image pixel = %v, want green", got)
	}
	if err := s.Text("\n", false); err != nil {
		t.Fatal(err)
	}
	awaitImageText(t, s, win, "READY2")
	if len(win.Snapshot().Images) != 0 {
		t.Fatalf("deleted image still drawn: %+v", win.Snapshot().Images)
	}
	if len(v.imageCache) != 0 {
		t.Fatalf("deleted image stayed cached: %d", len(v.imageCache))
	}
}

func TestInlineImagePNGAndPaddingClip(t *testing.T) {
	src := pngForColor(t, 12, 20, imagecolor.NRGBA{0, 80, 255, 255})
	raw := append([]byte("\x1b[2;3H"), []byte(fmt.Sprintf("\x1b_Ga=T,f=100,q=2,i=20;%s\x1b\\", base64.StdEncoding.EncodeToString(src)))...)
	v := &View{FontSize: 15, PaddingX: 7, PaddingY: 5, Background: 0x101010}
	s, win := openImageSession(t, v, raw)
	awaitImageText(t, s, win, "READY0")
	images := win.Snapshot().Images
	if len(images) != 1 {
		t.Fatalf("PNG image not shown: %+v", images)
	}
	img := images[0]
	if img.Bounds.Width != 12 || img.Bounds.Height != 20 {
		t.Fatalf("PNG bounds = %+v", img.Bounds)
	}
	if absInt(int(img.Bounds.X-(v.bounds.X+2*v.cellW))) > 1 || absInt(int(img.Bounds.Y-(v.bounds.Y+v.cellH))) > 1 {
		t.Fatalf("PNG placement %+v outside padded grid %+v at row/col", img.Bounds, v.bounds)
	}
	if got := screenRGB(win, int(img.Bounds.X+2), int(img.Bounds.Y+2)); got != [3]uint8{0, 80, 255} {
		t.Fatalf("PNG pixel = %v, want blue", got)
	}
	// The padding above/left of the grid does not paint the image.
	if got := screenRGB(win, 1, 1); got == [3]uint8{0, 80, 255} {
		t.Fatal("image painted into the pane padding")
	}
}

func pngForColor(t *testing.T, w, h int, c imagecolor.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestInlineImageScrollsAndAltScreen(t *testing.T) {
	// Place a two-cell image on row 4, then scroll it up and finally offscreen.
	raw0 := append([]byte("\x1b[4;3H"), kittyBytes(32, 7, 2, 2, solidPixels(2, 2, 255, 0, 0, 255), ",C=1,c=2,r=2")...)
	raw0 = append(raw0, []byte("\x1b[1;1H")...)
	raw1 := []byte("\x1b[999;1H\r\n\r\n")
	raw2 := bytes.Repeat([]byte("\r\n"), 20)
	v := &View{FontSize: 15}
	s, win := openImageSession(t, v, raw0, raw1, raw2)
	awaitImageText(t, s, win, "READY0")
	first := win.Snapshot().Images
	if len(first) != 1 {
		t.Fatalf("initial images = %+v", first)
	}
	y0 := first[0].Bounds.Y
	s.Text("\n", false)
	awaitImageText(t, s, win, "READY1")
	scrolled := win.Snapshot().Images
	if len(scrolled) != 1 {
		t.Fatalf("scrolled image disappeared early: %+v", scrolled)
	}
	if scrolled[0].Bounds.Y >= y0 {
		t.Fatalf("scroll did not move image up: %v -> %v", y0, scrolled[0].Bounds.Y)
	}
	s.Text("\n", false)
	awaitImageText(t, s, win, "READY2")
	if len(win.Snapshot().Images) != 0 {
		t.Fatalf("scrolled-off image still drawn: %+v", win.Snapshot().Images)
	}
	if len(v.imageCache) != 0 {
		t.Fatalf("scrolled-off image stayed cached: %d", len(v.imageCache))
	}

	// An image on the alternate screen goes when the program returns to the
	// main screen.
	alt := append([]byte("\x1b[?1049h\x1b[2;2H"), kittyBytes(32, 9, 2, 2, solidPixels(2, 2, 0, 255, 0, 255), ",C=1,c=2,r=2")...)
	alt = append(alt, []byte("\x1b[1;1H")...)
	main := []byte("\x1b[?1049l")
	v2 := &View{FontSize: 15}
	s2, win2 := openImageSession(t, v2, alt, main)
	awaitImageText(t, s2, win2, "READY0")
	if len(win2.Snapshot().Images) != 1 {
		t.Fatalf("alt screen image missing: %+v", win2.Snapshot().Images)
	}
	s2.Text("\n", false)
	awaitImageText(t, s2, win2, "READY1")
	if len(win2.Snapshot().Images) != 0 {
		t.Fatalf("alt screen image leaked to main screen: %+v", win2.Snapshot().Images)
	}
	if len(v2.imageCache) != 0 {
		t.Fatalf("alt screen image stayed cached: %d", len(v2.imageCache))
	}
}

func TestInlineImageClippedToPaddedGridAndFollowsCellSize(t *testing.T) {
	raw := append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 2, 2, solidPixels(2, 2, 255, 0, 0, 255), ",C=1,c=999,r=999")...)
	raw = append(raw, []byte("\x1b[1;1H")...)
	v := &View{FontSize: 15, PaddingX: 8, PaddingY: 6, Background: 0x101010}
	s, win := openImageSession(t, v, raw)
	awaitImageText(t, s, win, "READY0")
	images := win.Snapshot().Images
	if len(images) != 1 {
		t.Fatalf("images = %+v", images)
	}
	img := images[0]
	if img.Bounds.Width <= v.bounds.Width || img.Bounds.Height <= v.bounds.Height {
		t.Fatalf("test image %+v was not larger than grid %+v", img.Bounds, v.bounds)
	}
	cols, rows := s.Size()
	grid := gfx.Rect{X: v.bounds.X, Y: v.bounds.Y, Width: float32(cols) * v.cellW, Height: float32(rows) * v.cellH}
	if !img.HasClip || img.ClipOf != grid {
		t.Fatalf("image clip = %+v (%v), want grid %+v", img.ClipOf, img.HasClip, grid)
	}
	if got := screenRGB(win, int(v.bounds.X+3), int(v.bounds.Y+3)); got != [3]uint8{255, 0, 0} {
		t.Fatalf("inside grid pixel = %v, want red", got)
	}
	if got := screenRGB(win, int(v.bounds.X)-3, int(v.bounds.Y)+3); got == [3]uint8{255, 0, 0} {
		t.Fatal("image painted into the left padding")
	}
	if got := screenRGB(win, int(v.bounds.X)+3, int(v.bounds.Y+v.bounds.Height)+3); got == [3]uint8{255, 0, 0} {
		t.Fatal("image painted into the bottom padding")
	}
	// The leftover margin inside the pane below the last full row stays
	// unpainted: the image clips to the exact rows by cols grid.
	if marginY := v.bounds.Y + float32(rows)*v.cellH + 3; marginY < v.bounds.Y+v.bounds.Height {
		if got := screenRGB(win, int(v.bounds.X+3), int(marginY)); got == [3]uint8{255, 0, 0} {
			t.Fatalf("image painted into the bottom row remainder at y=%v", marginY)
		}
	}
	// A window resize that leaves a right remainder still clips at the grid
	// and recomputes its geometry.
	if err := win.Resize(403, 200); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	cols, rows = s.Size()
	grid = gfx.Rect{X: v.bounds.X, Y: v.bounds.Y, Width: float32(cols) * v.cellW, Height: float32(rows) * v.cellH}
	if !win.Snapshot().Images[0].HasClip || win.Snapshot().Images[0].ClipOf != grid {
		t.Fatalf("resized image clip = %+v, want grid %+v", win.Snapshot().Images[0], grid)
	}
	if marginX := grid.X + grid.Width + 1; marginX < v.bounds.X+v.bounds.Width {
		if got := screenRGB(win, int(marginX), int(grid.Y+3)); got == [3]uint8{255, 0, 0} {
			t.Fatalf("image painted into the right remainder at x=%v", marginX)
		}
	}
	if err := win.Resize(400, 200); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}

	// A larger cell size moves and resizes a c/r placement on the next frame.
	raw2 := append([]byte("\x1b[1;3H"), kittyBytes(32, 8, 2, 2, solidPixels(2, 2, 0, 255, 0, 255), ",C=2,c=2,r=2")...)
	raw2 = append(raw2, []byte("\x1b[1;1H")...)
	v2 := &View{FontSize: 15, PaddingX: 8, PaddingY: 6}
	s2, win2 := openImageSession(t, v2, raw2)
	awaitImageText(t, s2, win2, "READY0")
	before := win2.Snapshot().Images[0].Bounds
	v2.FontSize = 22
	if err := win2.Frame(); err != nil {
		t.Fatal(err)
	}
	after := win2.Snapshot().Images[0].Bounds
	if after.Width <= before.Width || after.Height <= before.Height || after.X <= before.X {
		t.Fatalf("placement did not follow new cell size: before=%+v after=%+v", before, after)
	}
}

func TestInlineImageZOrder(t *testing.T) {
	var raw bytes.Buffer
	raw.WriteString("\x1b[1;1H")
	raw.Write(kittyBytes(32, 1, 2, 2, solidPixels(2, 2, 0, 0, 255, 255), ",C=1,c=1,r=1,z=-1073741825"))
	raw.WriteString("\x1b[1;1H\x1b[42m \x1b[0m")
	raw.WriteString("\x1b[2;1H")
	raw.Write(kittyBytes(32, 2, 2, 2, solidPixels(2, 2, 255, 0, 0, 255), ",C=1,c=1,r=1,z=-1"))
	raw.WriteString("\x1b[2;1H\x1b[42m \x1b[0m")
	raw.WriteString("\x1b[3;1H")
	raw.Write(kittyBytes(32, 3, 2, 2, solidPixels(2, 2, 0, 0, 255, 255), ",C=1,c=1,r=1,z=0"))
	raw.WriteString("\x1b[3;1H\x1b[37m\u2588\x1b[0m")
	raw.WriteString("\x1b[4;1H")
	raw.Write(kittyBytes(32, 4, 2, 2, solidPixels(2, 2, 255, 128, 0, 255), ",C=1,c=1,r=1,z=-1"))
	raw.WriteString("\x1b[4;1H\x1b[37m\u2588\x1b[0m\x1b[5;1H")
	v := &View{FontSize: 15}
	s, win := openImageSession(t, v, raw.Bytes())
	awaitImageText(t, s, win, "READY0")
	images := win.Snapshot().Images
	if len(images) != 4 {
		t.Fatalf("z-order images = %d: %+v", len(images), images)
	}
	cw, ch := v.CellSize()
	at := func(row int) [3]uint8 {
		return screenRGB(win, int(v.bounds.X+cw/2), int(v.bounds.Y+float32(row)*ch+ch/2))
	}
	// z < -1<<30 is under the cell's green background.
	if got := at(0); !(got[1] > got[0] && got[1] > got[2]) || got == [3]uint8{0, 0, 255} {
		t.Fatalf("below-background image pixel = %v, want cell green", got)
	}
	// z = -1 sits above the green background and below text.
	if got := at(1); got != [3]uint8{255, 0, 0} {
		t.Fatalf("below-text image over background = %v, want red", got)
	}
	// z = 0 covers the white block text.
	if got := at(2); got != [3]uint8{0, 0, 255} {
		t.Fatalf("above-text image over text = %v, want blue", got)
	}
	// A below-text image does not cover text glyphs: the white block stays.
	if got := at(3); !(got[0] >= 180 && got[1] >= 180 && got[2] >= 180 && absInt(int(got[0])-int(got[1])) <= 20 && absInt(int(got[1])-int(got[2])) <= 20) {
		t.Fatalf("below-text image covered white block text: %v", got)
	}
}

func TestInlineVirtualPlaceholders(t *testing.T) {
	// An image 4x2 pixels, red top row and blue bottom row, placed virtually
	// in four by two cells.
	px := []byte{
		255, 0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255,
		0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255, 255, 0, 0, 255, 255,
	}
	var raw bytes.Buffer
	raw.WriteString("\x1b[1;1H")
	raw.Write(kittyBytes(32, 7, 4, 2, px, ",U=1,c=4,r=2"))
	const p = "\U0010EEEE"
	const row0, row1 = "\u0305", "\u030d"
	raw.WriteString("\x1b[2;3H\x1b[38;5;7m" + p + row0 + row0 + strings.Repeat(p, 3))
	raw.WriteString("\x1b[3;3H" + p + row1 + strings.Repeat(p, 3))
	raw.WriteString("\x1b[0m\x1b[1;1H")
	v := &View{FontSize: 15}
	s, win := openImageSession(t, v, raw.Bytes())
	awaitImageText(t, s, win, "READY0")
	if len(win.Snapshot().Images) == 0 {
		t.Fatal("virtual placeholder drew no image regions")
	}
	snap := win.Snapshot()
	if len(snap.Images) != 2 {
		t.Fatalf("virtual runs = %d, want 2: %+v", len(snap.Images), snap.Images)
	}
	cw, _ := v.CellSize()
	if snap.Images[0].Bounds.X != v.bounds.X+2*cw {
		t.Fatalf("virtual run x = %v, want col 2 at %v", snap.Images[0].Bounds.X, v.bounds.X+2*cw)
	}
	for i, want := range [][3]uint8{{255, 0, 0}, {0, 0, 255}} {
		r := snap.Images[i].Bounds
		got := screenRGB(win, int(r.X+r.Width/2), int(r.Y+r.Height/2))
		if got != want {
			t.Fatalf("virtual region %d pixel = %v, want %v (bounds=%+v)", i, got, want, r)
		}
	}
	// A placeholder outside the run has no image pixels.
	if got := screenRGB(win, int(v.bounds.X+cw/2), int(v.bounds.Y+3*v.cellH/2)); got == [3]uint8{255, 0, 0} || got == [3]uint8{0, 0, 255} {
		t.Fatalf("placeholder painted outside its run: %v", got)
	}
}

func TestInlineImageLimitRejectsOverBudget(t *testing.T) {
	over := append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 8, 8, solidPixels(8, 8, 255, 0, 0, 255), ",C=1,c=1,r=1")...)
	v := &View{FontSize: 15}
	s, win := openImageSession(t, v, []byte("\x1b[1;1H"), over)
	awaitImageText(t, s, win, "READY0")
	s.SetImageLimit(16)
	if err := s.Text("go\n", false); err != nil {
		t.Fatal(err)
	}
	awaitImageText(t, s, win, "READY1")
	if len(win.Snapshot().Images) != 0 {
		t.Fatalf("over-limit image was drawn: %+v", win.Snapshot().Images)
	}
	if len(v.imageCache) != 0 {
		t.Fatalf("over-limit image was cached: %d", len(v.imageCache))
	}
}

func TestInlineImageClipsToPane(t *testing.T) {
	raw := append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 2, 2, solidPixels(2, 2, 255, 0, 0, 255), ",C=1,c=999,r=999")...)
	dir := t.TempDir()
	file := filepath.Join(dir, "img.bin")
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	script := "printf 'READY0\\n'; read _; cat " + imageShellQuote(file) + "; printf 'READY1\\n'; read _"
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	v := &View{Session: s, FontSize: 15}
	left := gfx.Rect{Width: 180, Height: 150}
	space := gfx.RGB(7, 8, 9)
	var inv app.Invalidator
	win, err := headless.Open(app.Config{
		Width: 400, Height: 200, Invalidator: &inv,
		Paint: func(c *gfx.Canvas, size gfx.Size) {
			c.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, space)
			v.Paint(c, left, true)
		},
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	await := func(marker string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !strings.Contains(s.Contents(), marker) {
			if err := win.Frame(); err != nil {
				t.Fatal(err)
			}
			if time.Now().After(deadline) {
				t.Fatalf("pane session did not print %s", marker)
			}
			time.Sleep(time.Millisecond)
		}
		win.Frame()
	}
	await("READY0")
	if err := s.Text("go\n", false); err != nil {
		t.Fatal(err)
	}
	await("READY1")
	images := win.Snapshot().Images
	if len(images) != 1 {
		t.Fatalf("pane images = %+v", images)
	}
	cols, rows := s.Size()
	grid := gfx.Rect{X: 0, Y: 0, Width: float32(cols) * v.cellW, Height: float32(rows) * v.cellH}
	if !images[0].HasClip || images[0].ClipOf != grid {
		t.Fatalf("pane image clip = %+v, want %+v", images[0].ClipOf, grid)
	}
	if got := screenRGB(win, 30, 30); got != [3]uint8{255, 0, 0} {
		t.Fatalf("inside pane pixel = %v, want red", got)
	}
	if got := screenRGB(win, 220, 30); got != [3]uint8{7, 8, 9} {
		t.Fatalf("right of pane pixel = %v, want outside color", got)
	}
	if got := screenRGB(win, 30, 180); got != [3]uint8{7, 8, 9} {
		t.Fatalf("below pane pixel = %v, want outside color", got)
	}
}
