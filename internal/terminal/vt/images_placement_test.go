package vt

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func kittyRGBA(id, w, h int, px []byte, keys string) []byte {
	return []byte(fmt.Sprintf("\x1b_Ga=T,f=32,s=%d,v=%d,i=%d,q=2%s;%s\x1b\\",
		w, h, id, keys, base64.StdEncoding.EncodeToString(px)))
}

func solidRGB(w, h int, r, g, b, a byte) []byte {
	px := make([]byte, 4*w*h)
	for i := 0; i < w*h; i++ {
		px[4*i], px[4*i+1], px[4*i+2], px[4*i+3] = r, g, b, a
	}
	return px
}

func collectPlacements(term *Terminal) []Placement {
	var out []Placement
	term.Placements(func(p Placement) { out = append(out, p) })
	return out
}

func TestPlacementsAndImageFormats(t *testing.T) {
	loadLib(t)
	term, err := NewTerminal(10, 5, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	if err := term.Resize(10, 5, 8, 16); err != nil {
		t.Fatal(err)
	}
	red := solidRGB(16, 32, 255, 0, 0, 255)
	term.Write(append([]byte("\x1b[2;3H"), kittyRGBA(7, 16, 32, red, ",C=1")...))
	ps := collectPlacements(term)
	if len(ps) != 1 {
		t.Fatalf("placements = %+v", ps)
	}
	p := ps[0]
	if p.ImageID != 7 || p.Virtual || !p.Visible || p.Col != 2 || p.Row != 1 {
		t.Fatalf("placement = %+v", p)
	}
	if p.Width != 16 || p.Height != 32 || p.Cols != 2 || p.Rows != 2 {
		t.Fatalf("placement geometry = %+v", p)
	}
	if p.SrcX != 0 || p.SrcY != 0 || p.SrcW != 16 || p.SrcH != 32 || p.Z != 0 {
		t.Fatalf("placement source/z = %+v", p)
	}
	img, ok := term.Image(7)
	if !ok || img.Format != ImageRGBA || img.Width != 16 || img.Height != 32 || !bytes.Equal(img.Pixels, red) {
		t.Fatalf("image = %+v ok=%v", img, ok)
	}
	if term.ImageGeneration(7) == 0 {
		t.Fatal("image generation is zero")
	}

	// RGB wire format (f=24) arrives as ImageRGB.
	rgb := []byte{0, 255, 0, 0, 0, 255}
	term.Write([]byte(fmt.Sprintf("\x1b[1;1H\x1b_Ga=T,f=24,s=2,v=1,i=9,q=2;%s\x1b\\",
		base64.StdEncoding.EncodeToString(rgb))))
	img, ok = term.Image(9)
	if !ok || img.Format != ImageRGB || img.Width != 2 || img.Height != 1 {
		t.Fatalf("RGB image = %+v ok=%v", img, ok)
	}
	rgbPlaced := false
	for _, pl := range collectPlacements(term) {
		if pl.ImageID == 9 && pl.Col == 0 && pl.Row == 0 && pl.Width == 2 && pl.Height == 1 {
			rgbPlaced = true
		}
	}
	if !rgbPlaced {
		t.Fatalf("RGB placement missing: %+v", collectPlacements(term))
	}

	// Chunked PNG (f=100) decodes to RGBA and places.
	src := image.NewNRGBA(image.Rect(0, 0, 8, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 8; x++ {
			src.SetNRGBA(x, y, color.NRGBA{G: 255, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, src); err != nil {
		t.Fatal(err)
	}
	enc := base64.StdEncoding.EncodeToString(pngBuf.Bytes())
	term.Write([]byte("\x1b[3;2H\x1b_Ga=T,f=100,q=2,m=1,i=10;" + enc[:40] + "\x1b\\\x1b_Gm=0;" + enc[40:] + "\x1b\\"))
	img, ok = term.Image(10)
	if !ok || img.Format != ImageRGBA {
		t.Fatalf("PNG image = %+v ok=%v", img, ok)
	}
	foundPNG := false
	for _, pl := range collectPlacements(term) {
		if pl.ImageID == 10 && pl.Col == 1 && pl.Row == 2 && pl.Width == 8 && pl.Height == 16 {
			foundPNG = true
		}
	}
	if !foundPNG {
		t.Fatalf("PNG placement missing: %+v", collectPlacements(term))
	}

	// Virtual placement metadata carries U/cols/rows.
	term.Write(append([]byte("\x1b[5;1H"), kittyRGBA(11, 16, 32, red, ",U=1,p=3,c=2,r=2")...))
	virtual := false
	for _, pl := range collectPlacements(term) {
		if pl.ImageID == 11 && pl.Virtual && pl.ParamCols == 2 && pl.ParamRows == 2 && pl.ID == 3 {
			virtual = true
		}
	}
	if !virtual {
		t.Fatalf("virtual placement missing: %+v", collectPlacements(term))
	}

	// Deleting an image removes its placement and pixels.
	term.Write([]byte("\x1b_Ga=d,d=I,i=7,q=2\x1b\\"))
	for _, pl := range collectPlacements(term) {
		if pl.ImageID == 7 {
			t.Fatalf("deleted image still placed: %+v", pl)
		}
	}
	if _, ok := term.Image(7); ok {
		t.Fatal("deleted image still stored")
	}

	// A small limit refuses an image that would exceed it.
	term.SetImageLimit(16)
	term.Write(append([]byte("\x1b[1;1H"), kittyRGBA(12, 8, 8, solidRGB(8, 8, 1, 2, 3, 255), "")...))
	if _, ok := term.Image(12); ok {
		t.Fatal("image over the image limit was accepted")
	}
	for _, pl := range collectPlacements(term) {
		if pl.ImageID == 12 {
			t.Fatalf("over-limit image was placed: %+v", pl)
		}
	}
}

func TestPlacementsDeleteAll(t *testing.T) {
	loadLib(t)
	term, err := NewTerminal(10, 5, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	if err := term.Resize(10, 5, 8, 16); err != nil {
		t.Fatal(err)
	}
	term.Write(append([]byte("\x1b[1;1H"), kittyRGBA(21, 8, 16, solidRGB(8, 16, 255, 0, 0, 255), ",C=1")...))
	term.Write(append([]byte("\x1b[2;1H"), kittyRGBA(22, 8, 16, solidRGB(8, 16, 0, 255, 0, 255), ",C=1")...))
	if got := len(collectPlacements(term)); got != 2 {
		t.Fatalf("placements before delete = %d, want 2", got)
	}
	term.Write([]byte("\x1b_Ga=d,d=a,q=2\x1b\\"))
	if got := len(collectPlacements(term)); got != 0 {
		t.Fatalf("placements after d=a = %d, want 0", got)
	}
}

// TestImageBudgetEvictsOldestAndRejectsOversize covers Ghostty's two budget
// outcomes: a new image over the total budget evicts the oldest stored image
// (and its placements), while one image larger than the limit is rejected and
// leaves existing images alone.
func TestImageBudgetEvictsOldestAndRejectsOversize(t *testing.T) {
	loadLib(t)
	term, err := NewTerminal(10, 5, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	if err := term.Resize(10, 5, 8, 16); err != nil {
		t.Fatal(err)
	}
	term.SetImageLimit(64)
	// Each 4x4 RGBA image is exactly 64 bytes; the second evicts the first.
	term.Write(append([]byte("\x1b[1;1H"), kittyRGBA(1, 4, 4, solidRGB(4, 4, 255, 0, 0, 255), ",C=1")...))
	term.Write(append([]byte("\x1b[2;1H"), kittyRGBA(2, 4, 4, solidRGB(4, 4, 0, 255, 0, 255), ",C=1")...))
	if _, ok := term.Image(1); ok {
		t.Fatal("oldest image survived the total budget")
	}
	if _, ok := term.Image(2); !ok {
		t.Fatal("newest image was not kept after evicting the oldest")
	}
	ps := collectPlacements(term)
	if len(ps) != 1 || ps[0].ImageID != 2 {
		t.Fatalf("placements after eviction = %+v, want only image 2", ps)
	}
	// A single image larger than the whole limit is refused, not admitted by
	// evicting the image already shown.
	term.Write(append([]byte("\x1b[3;1H"), kittyRGBA(3, 8, 8, solidRGB(8, 8, 0, 0, 255, 255), ",C=1")...))
	if _, ok := term.Image(3); ok {
		t.Fatal("oversize individual image was accepted")
	}
	if _, ok := term.Image(2); !ok {
		t.Fatal("rejected image evicted an existing image")
	}
	ps = collectPlacements(term)
	if len(ps) != 1 || ps[0].ImageID != 2 {
		t.Fatalf("placements after rejection = %+v, want image 2 preserved", ps)
	}
}

// TestGrayWireFormatsRefused records that libghostty's Kitty protocol accepts
// PNG and RGB/RGBA but refuses f=3/f=4; termview keeps Gray/GrayAlpha decoding
// for the vt.Image API and PNG-decoded pixels only.
func TestGrayWireFormatsRefused(t *testing.T) {
	loadLib(t)
	term, err := NewTerminal(10, 5, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	if err := term.Resize(10, 5, 8, 16); err != nil {
		t.Fatal(err)
	}
	term.SetImageLimit(1 << 20)
	wire := func(f, id int, px []byte) {
		term.Write([]byte(fmt.Sprintf("\x1b[%d;1H\x1b_Ga=T,f=%d,s=2,v=1,i=%d,q=2;%s\x1b\\",
			id, f, id, base64.StdEncoding.EncodeToString(px))))
	}
	wire(3, 4, []byte{1, 2})
	wire(4, 5, []byte{1, 2, 3, 4})
	if _, ok := term.Image(4); ok {
		t.Fatal("f=3 gray wire image was accepted")
	}
	if _, ok := term.Image(5); ok {
		t.Fatal("f=4 gray-alpha wire image was accepted")
	}
	if ps := collectPlacements(term); len(ps) != 0 {
		t.Fatalf("refused gray image left placements: %+v", ps)
	}
}
