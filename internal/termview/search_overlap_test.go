//go:build linux || darwin

package termview

import (
	"testing"
)

func TestSearchOverlappingSelectedDrawsLast(t *testing.T) {
	raw := []byte("aaaa\r\n")
	v := &View{FontSize: 15, Background: 0x101010}
	s, win := openImageSessionAt(t, v, 400, 200, 1, raw, []byte("\x1b[1;1H"))
	awaitImageText(t, s, win, "READY0")
	if err := s.Find("aa"); err != nil {
		t.Fatal(err)
	}
	idx, total := finishSearch(t, s, win)
	if total < 2 || idx == 0 {
		t.Fatalf("search aa in aaaa = %d/%d, want overlapping matches with one selected", idx, total)
	}
	cols, rows := s.Size()
	spans := s.SearchSpans(cols, rows)
	var selRow, selX0, selX1 = -1, 0, 0
	for _, sp := range spans {
		if sp.Selected {
			selRow, selX0, selX1 = sp.Row, sp.X0, sp.X1
		}
	}
	if selRow < 0 {
		t.Fatalf("no selected span: %+v", spans)
	}
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	at := func(x, y int) [3]uint8 {
		r, g, bl, _ := img.At(x, y).RGBA()
		return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8)}
	}
	// Every cell of the selected span stays orange even when a later normal
	// span in draw order overlaps it.
	for x := selX0; x <= selX1; x++ {
		px := int(b.X + float32(x)*cw + 1)
		py := int(b.Y + float32(selRow)*ch + 1)
		if got := at(px, py); got != [3]uint8{0xf2, 0xa5, 0x7e} {
			t.Fatalf("selected overlap cell %d of span %+v = %v, want orange", x, spans, got)
		}
	}
	win.Close()
}
