//go:build linux || darwin

package icons_test

import (
	"image"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/icons"
)

type shapeBaseline struct {
	key     string
	tail    [3]uint8
	faceMin [2]int // expected bounds in the 128-unit viewbox, inclusive
	faceMax [2]int
	tailMin [2]int
	tailMax [2]int
}

func RGB(hex uint32) [3]uint8 {
	return [3]uint8{uint8(hex >> 16), uint8(hex >> 8), uint8(hex)}
}

// whiteIcon paints one compiled layer as solid white, so anti-aliased pixels
// of other colors or gradients cannot be mistaken for the shape being measured.
func whiteIcon(icon gfx.Icon, layer gfx.IconLayer) gfx.Icon {
	layer.Fill = gfx.RGBA(255, 255, 255, 1)
	layer.Gradient = nil
	return gfx.Icon{
		ViewBox:    icon.ViewBox,
		ViewHeight: icon.ViewHeight,
		Layers:     []gfx.IconLayer{layer},
	}
}

func TestPresetShapeGeometry(t *testing.T) {
	baselines := []shapeBaseline{
		{"pwsh7:official", RGB(0xf8fafc), [2]int{4, 4}, [2]int{123, 123}, [2]int{71, 77}, [2]int{100, 90}},
		{"pwsh7:violet", RGB(0xf8fafc), [2]int{4, 4}, [2]int{123, 123}, [2]int{71, 77}, [2]int{100, 90}},
		{"pwsh7:light", RGB(0x18181b), [2]int{4, 4}, [2]int{123, 123}, [2]int{71, 77}, [2]int{100, 90}},
		{"powershell:classic", RGB(0x93c5fd), [2]int{4, 4}, [2]int{123, 123}, [2]int{71, 77}, [2]int{100, 90}},
		{"powershell:ocean", RGB(0xa5f3fc), [2]int{4, 4}, [2]int{123, 123}, [2]int{71, 77}, [2]int{100, 90}},
		{"powershell:amber", RGB(0xf59e0b), [2]int{4, 4}, [2]int{123, 123}, [2]int{71, 77}, [2]int{100, 90}},
		{"cmd:black", RGB(0xa1a1aa), [2]int{4, 16}, [2]int{123, 111}, [2]int{54, 84}, [2]int{83, 95}},
		{"cmd:matrix", RGB(0x4ade80), [2]int{4, 16}, [2]int{123, 111}, [2]int{54, 84}, [2]int{83, 95}},
		{"cmd:amber", RGB(0xfcd34d), [2]int{4, 16}, [2]int{123, 111}, [2]int{54, 84}, [2]int{83, 95}},
		{"bash:gnu", RGB(0xffffff), [2]int{4, 4}, [2]int{123, 123}, [2]int{59, 23}, [2]int{68, 104}},
		{"bash:ubuntu", RGB(0xffffff), [2]int{4, 4}, [2]int{123, 123}, [2]int{59, 23}, [2]int{68, 104}},
		{"bash:arch", RGB(0xf8fafc), [2]int{4, 4}, [2]int{123, 123}, [2]int{59, 23}, [2]int{68, 104}},
	}
	const cell = 128
	columns, rows := 4, 6
	// cells 0..11 hold each icon's face layer, 12..23 its tail/bar layer.
	draw := make(map[int]gfx.Icon, 24)
	for i, b := range baselines {
		icon, ok := icons.Preset(b.key)
		if !ok {
			t.Fatalf("icons.Preset(%q) missing", b.key)
		}
		if len(icon.Layers) < 2 {
			t.Fatalf("%s has no layers", b.key)
		}
		draw[i] = whiteIcon(icon, icon.Layers[0])
		tailIdx := -1
		for j, layer := range icon.Layers {
			if layer.Gradient != nil {
				continue
			}
			c := [3]uint8{
				uint8(layer.Fill.Red*255 + .5),
				uint8(layer.Fill.Green*255 + .5),
				uint8(layer.Fill.Blue*255 + .5),
			}
			if c == b.tail {
				tailIdx = j
				break
			}
		}
		if tailIdx < 0 {
			t.Fatalf("%s has no layer with tail color %v", b.key, b.tail)
		}
		draw[12+i] = whiteIcon(icon, icon.Layers[tailIdx])
	}
	config := app.Config{
		Width:  cell * columns,
		Height: cell * rows,
		Paint: func(c *gfx.Canvas, size gfx.Size) {
			c.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGB(0, 0, 0))
			for i := 0; i < 24; i++ {
				x, y := float32((i%columns)*cell), float32((i/columns)*cell)
				c.DrawIcon(draw[i], gfx.Rect{X: x, Y: y, Width: cell, Height: cell}, gfx.RGBA(255, 255, 255, 1))
			}
		},
	}
	win, err := headless.Open(config, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer win.Close()
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	white := func(r, g, b uint8) bool { return r > 128 && g > 128 && b > 128 }
	for i, b := range baselines {
		face := colorBounds(img, (i%columns)*cell, (i/columns)*cell, cell, white)
		if !face.ok {
			t.Fatalf("%s: face layer drew nothing", b.key)
		}
		assertNear(t, b.key+" face", face, b.faceMin, b.faceMax)
		ti := 12 + i
		tail := colorBounds(img, (ti%columns)*cell, (ti/columns)*cell, cell, white)
		if !tail.ok {
			t.Fatalf("%s: tail layer drew nothing", b.key)
		}
		assertNear(t, b.key+" tail", tail, b.tailMin, b.tailMax)
	}
}

type bounds struct {
	ok                     bool
	minX, minY, maxX, maxY int
}

func colorBounds(img *image.RGBA, ox, oy, cell int, match func(r, g, b uint8) bool) bounds {
	var out bounds
	for y := oy; y < oy+cell; y++ {
		for x := ox; x < ox+cell; x++ {
			c := img.RGBAAt(x, y)
			if !match(c.R, c.G, c.B) {
				continue
			}
			rx, ry := x-ox, y-oy
			if !out.ok {
				out = bounds{ok: true, minX: rx, minY: ry, maxX: rx, maxY: ry}
				continue
			}
			if rx < out.minX {
				out.minX = rx
			}
			if rx > out.maxX {
				out.maxX = rx
			}
			if ry < out.minY {
				out.minY = ry
			}
			if ry > out.maxY {
				out.maxY = ry
			}
		}
	}
	return out
}

func assertNear(t *testing.T, name string, got bounds, wantMin, wantMax [2]int) {
	t.Helper()
	const tol = 2
	check := func(label string, g, want int) {
		if g < want-tol || g > want+tol {
			t.Errorf("%s %s = %d, want %d±%d", name, label, g, want, tol)
		}
	}
	check("minX", got.minX, wantMin[0])
	check("minY", got.minY, wantMin[1])
	check("maxX", got.maxX, wantMax[0])
	check("maxY", got.maxY, wantMax[1])
}
