//go:build linux || darwin

package termview

import (
	"errors"
	"image"
	"math"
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

func isRedPixel(c [3]uint8) bool  { return c[0] > 200 && c[1] < 80 && c[2] < 80 }
func isBluePixel(c [3]uint8) bool { return c[2] > 200 && c[0] < 80 && c[1] < 80 }

// redSpan measures the contiguous red run from the image's top-left in the
// rendered device-pixel screenshot.
func redSpan(img image.Image, horizontal bool) int {
	n := 0
	for {
		var c [3]uint8
		if horizontal {
			if n >= img.Bounds().Dx() {
				break
			}
			color := img.At(n, 1)
			r, g, b, _ := color.RGBA()
			c = [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
		} else {
			if n >= img.Bounds().Dy() {
				break
			}
			color := img.At(1, n)
			r, g, b, _ := color.RGBA()
			c = [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
		}
		if !isRedPixel(c) {
			break
		}
		n++
	}
	return n
}

func TestInlineImageHiDPIGeometryAndSpan(t *testing.T) {
	raw := append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 8, 8, solidPixels(8, 8, 255, 0, 0, 255), ",C=1")...)
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		v := &View{FontSize: 15}
		s, win := openImageSessionAt(t, v, 400, 200, scale, raw)
		awaitImageText(t, s, win, "READY0")
		images := win.Snapshot().Images
		if len(images) != 1 {
			t.Fatalf("scale %v images = %+v", scale, images)
		}
		im := images[0]
		want := float32(8 / scale)
		if abs32(im.Bounds.Width-want) > 0.02 || abs32(im.Bounds.Height-want) > 0.02 {
			t.Fatalf("scale %v bounds = %+v, want 8 source pixels = %v logical", scale, im.Bounds, want)
		}
		if im.Bounds.X != 0 || im.Bounds.Y != 0 {
			t.Fatalf("scale %v placement moved: %+v", scale, im.Bounds)
		}
		if im.Source != (gfx.Rect{Width: 8, Height: 8}) {
			t.Fatalf("scale %v source = %+v, want 8x8 bitmap pixels", scale, im.Source)
		}
		if im.Bitmap.Width != 8 || im.Bitmap.Height != 8 {
			t.Fatalf("scale %v bitmap = %dx%d, want 8x8", scale, im.Bitmap.Width, im.Bitmap.Height)
		}
		shot, err := win.Image()
		if err != nil {
			t.Fatal(err)
		}
		if got := redSpan(shot, true); got != 8 {
			t.Fatalf("scale %v red width = %d device px, want 8 (bounds=%+v)", scale, got, im.Bounds)
		}
		if got := redSpan(shot, false); got != 8 {
			t.Fatalf("scale %v red height = %d device px, want 8 (bounds=%+v)", scale, got, im.Bounds)
		}
		win.Close()
	}
}

func TestInlineImageHiDPICellPlacements(t *testing.T) {
	raw := append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 8, 8, solidPixels(8, 8, 255, 0, 0, 255), ",C=1,c=2,r=2")...)
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		v := &View{FontSize: 15}
		s, win := openImageSessionAt(t, v, 400, 200, scale, raw)
		awaitImageText(t, s, win, "READY0")
		im := win.Snapshot().Images[0]
		cwDev := float32(int(v.cellW*float32(scale) + 0.5))
		chDev := float32(int(v.cellH*float32(scale) + 0.5))
		wantW := 2 * cwDev / float32(scale)
		wantH := 2 * chDev / float32(scale)
		if abs32(im.Bounds.Width-wantW) > 0.02 || abs32(im.Bounds.Height-wantH) > 0.02 {
			t.Fatalf("scale %v c=2,r=2 bounds = %+v, want %vx%v logical", scale, im.Bounds, wantW, wantH)
		}
		if scale == 2 && (im.Bounds.Width != 2*v.cellW || im.Bounds.Height != 2*v.cellH) {
			t.Fatalf("scale 2 c=2,r=2 bounds = %+v, want two cells %vx%v", im.Bounds, 2*v.cellW, 2*v.cellH)
		}
		shot, err := win.Image()
		if err != nil {
			t.Fatal(err)
		}
		// Viva rounds non-device-pixel image labels to whole logical pixels,
		// which can move a fractional-scale edge by one device pixel.
		if got := redSpan(shot, true); absInt(got-int(2*cwDev)) > 1 {
			t.Fatalf("scale %v c=2 red width = %d, want %d device px", scale, got, int(2*cwDev))
		}
		if got := redSpan(shot, false); absInt(got-int(2*chDev)) > 1 {
			t.Fatalf("scale %v r=2 red height = %d, want %d device px", scale, got, int(2*chDev))
		}
		win.Close()
	}
}

func TestInlineImageHiDPIGridClip(t *testing.T) {
	raw := append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 2, 2, solidPixels(2, 2, 0, 0, 255, 255), ",C=1,c=999,r=999")...)
	for _, scale := range []float64{1.25, 2} {
		v := &View{FontSize: 15}
		s, win := openImageSessionAt(t, v, 400, 200, scale, raw, []byte("\x1b[1;1H"))
		awaitImageText(t, s, win, "READY0")
		im := win.Snapshot().Images[0]
		cols, rows := s.Size()
		grid := gfx.Rect{X: v.bounds.X, Y: v.bounds.Y, Width: float32(cols) * v.cellW, Height: float32(rows) * v.cellH}
		if !im.HasClip || im.ClipOf != grid {
			t.Fatalf("scale %v clip = %+v, want exact grid %+v", scale, im, grid)
		}
		shot, err := win.Image()
		if err != nil {
			t.Fatal(err)
		}
		at := func(x, y int) [3]uint8 {
			r, g, b, _ := shot.At(x, y).RGBA()
			return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
		}
		insideX, insideY := int(grid.X*float32(scale))+10, int(grid.Y*float32(scale))+10
		if got := at(insideX, insideY); !isBluePixel(got) {
			t.Fatalf("scale %v inside grid pixel = %v, want blue", scale, got)
		}
		// P3-1: Viva's DrawBitmapRegion rounds the clipped label to logical
		// pixels at fractional scales, so up to one device pixel past the edge
		// can bleed; everything beyond that boundary row/column must stay
		// clear. Sample inside, at the boundary, and just past it.
		rightEnd := (grid.X + grid.Width) * float32(scale)
		bottomEnd := (grid.Y + grid.Height) * float32(scale)
		right := int(math.Floor(float64(rightEnd))) - 2
		bottom := int(math.Floor(float64(bottomEnd))) - 2
		if right >= 0 && right < shot.Bounds().Dx() {
			if got := at(right, insideY); !isBluePixel(got) {
				t.Fatalf("scale %v pixel inside right edge = %v, want blue", scale, got)
			}
		}
		if bottom >= 0 && bottom < shot.Bounds().Dy() {
			if got := at(insideX, bottom); !isBluePixel(got) {
				t.Fatalf("scale %v pixel inside bottom edge = %v, want blue", scale, got)
			}
		}
		right = int(math.Ceil(float64(rightEnd)))
		bottom = int(math.Ceil(float64(bottomEnd)))
		for i := 1; i <= 3; i++ {
			if x := right + i; x < shot.Bounds().Dx() {
				if got := at(x, insideY); isBluePixel(got) {
					t.Fatalf("scale %v image bled past the 1px limit at x=%d: %v (grid=%+v)", scale, x, got, grid)
				}
			}
			if y := bottom + i; y < shot.Bounds().Dy() {
				if got := at(insideX, y); isBluePixel(got) {
					t.Fatalf("scale %v image bled past the 1px limit at y=%d: %v (grid=%+v)", scale, y, got, grid)
				}
			}
		}
		win.Close()
	}
}

func startImageView(t *testing.T, v *View, raw []byte) *terminal.Session {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "b.bin")
	if err := os.WriteFile(file, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "run.sh")
	body := "#!/bin/sh\ncat " + imageShellQuote(file) + "\nprintf 'READY\\n'\nread _\n"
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
	v.Session = s
	return s
}

func TestInlineImageSplitViewsUniqueBitmapIDs(t *testing.T) {
	v1 := &View{FontSize: 15}
	s1 := startImageView(t, v1, append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 8, 8, solidPixels(8, 8, 255, 0, 0, 255), ",C=1")...))
	v2 := &View{FontSize: 15}
	s2 := startImageView(t, v2, append([]byte("\x1b[1;1H"), kittyBytes(32, 7, 8, 8, solidPixels(8, 8, 0, 255, 0, 255), ",C=1")...))
	left := gfx.Rect{Width: 200, Height: 200}
	right := gfx.Rect{X: 200, Width: 200, Height: 200}
	var inv app.Invalidator
	win, err := headless.Open(app.Config{
		Width: 400, Height: 200, Invalidator: &inv,
		Paint: func(c *gfx.Canvas, size gfx.Size) {
			c.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGB(0, 0, 0))
			v1.Paint(c, left, true)
			v2.Paint(c, right, true)
		},
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	deadline := time.Now().Add(5 * time.Second)
	for !(strings.Contains(s1.Contents(), "READY") && strings.Contains(s2.Contents(), "READY")) {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("split views did not print READY")
		}
		time.Sleep(time.Millisecond)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	images := win.Snapshot().Images
	if len(images) != 2 {
		t.Fatalf("split images = %+v", images)
	}
	if images[0].Bitmap.ID == 0 || images[1].Bitmap.ID == 0 || images[0].Bitmap.ID == images[1].Bitmap.ID {
		t.Fatalf("split bitmap ids = %d and %d, want unique non-zero", images[0].Bitmap.ID, images[1].Bitmap.ID)
	}
}

func TestViewPointerAndWheelUseDevicePixels(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "mouse.sh")
	body := "#!/bin/sh\n" +
		"stty raw -echo 2>/dev/null || true\n" +
		"printf '\\033[?1000h\\033[?1006h'\n" +
		"printf 'READY\\n'\n" +
		"dd bs=1 count=9 2>/dev/null | od -An -tx1\n" +
		"dd bs=1 count=9 2>/dev/null | od -An -tx1\n" +
		"dd bs=1 count=10 2>/dev/null | od -An -tx1\n" +
		"cat\n"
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
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	if err := win.Resize(400, 200); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !s.MouseTracking() {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("mouse reporting not enabled")
		}
		time.Sleep(time.Millisecond)
	}
	win.Frame()
	// Scale 2 leaves the logical cell at 7.5x22 and the device cell at 15x44.
	cw, ch := v.CellSize()
	if cw != 7.5 || ch != 22 {
		t.Fatalf("scale 2 cell = %vx%v, want 7.5x22", cw, ch)
	}
	x, y := v.bounds.X+(4+0.5)*cw, v.bounds.Y+(2+0.5)*ch
	time.Sleep(30 * time.Millisecond)
	if err := win.Click(x, y); err != nil {
		t.Fatal(err)
	}
	// Press and release land in device cell column 5, row 3 (1-based).
	await := func(want string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !strings.Contains(s.Contents(), want) {
			if err := win.Frame(); err != nil {
				t.Fatal(err)
			}
			if time.Now().After(deadline) {
				t.Fatalf("timeout waiting for mouse report %q; screen %q", want, s.Contents())
			}
			time.Sleep(time.Millisecond)
		}
	}
	await("1b 5b 3c 30 3b 35 3b 33 4d")
	await("1b 5b 3c 30 3b 35 3b 33 6d")
	// A wheel notch at the same logical point reports the same device cell.
	if err := win.Scroll(gfx.ScrollEvent{X: x, Y: y, DeltaY: -v.cursor.Height}); err != nil {
		t.Fatal(err)
	}
	await("1b 5b 3c 36 34 3b 35 3b 33 4d")
}

func TestValidScaleGuardsNonFinite(t *testing.T) {
	for _, scale := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		if got := validScale(scale); got != 1 {
			t.Errorf("validScale(%v) = %v, want 1", scale, got)
		}
		v := &View{scale: scale, cellW: 7.5, cellH: 22}
		if got := v.renderScale(); got != 1 {
			t.Errorf("renderScale(%v) = %v, want 1", scale, got)
		}
		cw, ch := v.cellPixels()
		if cw != 8 || ch != 22 {
			t.Errorf("cellPixels(%v) = %d,%d, want 8,22", scale, cw, ch)
		}
	}
	if got := validScale(1.25); got != 1.25 {
		t.Errorf("validScale(1.25) = %v", got)
	}
}
