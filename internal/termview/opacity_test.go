//go:build linux || darwin

package termview

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"
)

func TestViewOpacityFadesImagesOnce(t *testing.T) {
	for _, opacity := range []float32{1, .5, .3} {
		var raw bytes.Buffer
		raw.WriteString("\x1b[1;1H")
		raw.Write(kittyBytes(32, 1, 4, 4, solidPixels(4, 4, 255, 0, 0, 255), ",C=1,c=4,r=4"))
		v := &View{FontSize: 15, Opacity: opacity, PaddingX: 8, PaddingY: 6}
		_, win := openImageSession(t, v, raw.Bytes())
		awaitImageText(t, v.Session, win, "READY0")
		images := win.Snapshot().Images
		if len(images) != 1 {
			t.Fatalf("opacity %v: images = %+v", opacity, images)
		}
		wantFade := 1 - opacity
		if math.Abs(float64(images[0].Fade-wantFade)) > 0.001 {
			t.Fatalf("opacity %v: image fade = %v, want %v", opacity, images[0].Fade, wantFade)
		}
		img, err := win.Image()
		if err != nil {
			t.Fatal(err)
		}
		center := images[0].Bounds
		px := img.RGBAAt(int(center.X+center.Width/2), int(center.Y+center.Height/2))
		if opacity == 1 {
			if px.R != 255 || px.G != 0 || px.B != 0 {
				t.Fatalf("opaque image pixel = %v, want red", px)
			}
		} else if px.R >= 200 || px.R == 0 {
			t.Fatalf("opacity %v image pixel = %v, want faded red (R around %d)", opacity, px, int(float32(255)*opacity))
		}
	}
}

func TestViewOpacityFadesDecorationOnce(t *testing.T) {
	script := "printf '\\033[?25l\\033[4;38;2;255;0;0mU\\033[0m'; cat"
	v := &View{FontSize: 15, Opacity: .5}
	win := openViewSession(t, v, script)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(v.Session.Contents(), "U") {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for underlined text: %q", v.Session.Contents())
		}
		_ = win.Frame()
		time.Sleep(time.Millisecond)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range win.Snapshot().Primitives {
		c := p.Color
		if c.Red > .99 && c.Green < .01 && c.Blue < .01 &&
			math.Abs(float64(c.Alpha-.5)) < .01 && p.Bounds.Height < 3 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("underline decoration did not fade once to red alpha .5: %+v", win.Snapshot().Primitives)
	}
}
