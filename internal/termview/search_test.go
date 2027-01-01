//go:build linux || darwin

package termview

import (
	"strings"
	"testing"
	"time"

	"vivaterm/internal/terminal/vt"
)

func finishSearch(t *testing.T, s interface {
	Matches() (int, int, bool)
}, win interface{ Frame() error }) (int, int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		idx, total, busy := s.Matches()
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if !busy {
			return idx, total
		}
		if time.Now().After(deadline) {
			t.Fatalf("search did not finish: %d/%d", idx, total)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestSearchHighlightsAllAndSelected(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		raw := []byte("needle one\r\nplain\r\nneedle two\r\nneedle three\r\n")
		v := &View{FontSize: 15, Background: 0x101010}
		s, win := openImageSessionAt(t, v, 400, 200, scale, raw, []byte("\x1b[1;1H"))
		awaitImageText(t, s, win, "READY0")
		if err := s.Find("needle"); err != nil {
			t.Fatal(err)
		}
		idx, total := finishSearch(t, s, win)
		if total != 3 || idx == 0 {
			t.Fatalf("scale %v search = %d/%d, want 3 matches with one selected", scale, idx, total)
		}
		cols, rows := s.Size()
		spans := s.SearchSpans(cols, rows)
		if len(spans) != 3 {
			t.Fatalf("scale %v spans = %+v, want 3 rows", scale, spans)
		}
		selectedRow := -1
		for _, sp := range spans {
			if sp.Selected {
				selectedRow = sp.Row
			}
		}
		if selectedRow < 0 {
			t.Fatalf("scale %v no selected span: %+v", scale, spans)
		}
		img, err := win.Image()
		if err != nil {
			t.Fatal(err)
		}
		at := func(x, y int) [3]uint8 {
			r, g, b, _ := img.At(x, y).RGBA()
			return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
		}
		b := v.InnerBounds()
		cw, ch := v.CellSize()
		hasDark := false
		for _, sp := range spans {
			want := [3]uint8{0xff, 0xe0, 0x82}
			if sp.Selected {
				want = [3]uint8{0xf2, 0xa5, 0x7e}
			}
			for x := sp.X0; x <= sp.X1; x++ {
				px := int((b.X + float32(x)*cw + 1) * float32(scale))
				py := int((b.Y + float32(sp.Row)*ch + 1) * float32(scale))
				if got := at(px, py); got != want {
					t.Fatalf("scale %v match %+v pixel at cell %d = %v, want %v", scale, sp, x, got, want)
				}
			}
			// The match text is drawn in black over either highlight.
			for y := int((b.Y + float32(sp.Row)*ch) * float32(scale)); y < int((b.Y+float32(sp.Row+1)*ch)*float32(scale)); y++ {
				for x := int((b.X + float32(sp.X0)*cw) * float32(scale)); x < int((b.X+float32(sp.X1+1)*cw)*float32(scale)); x++ {
					c := at(x, y)
					if c[0] < 24 && c[1] < 24 && c[2] < 24 {
						hasDark = true
					}
				}
			}
		}
		if !hasDark {
			t.Fatalf("scale %v search text had no dark pixels", scale)
		}
		win.Close()
	}
}

func TestSearchHighlightsUpdateWithOutput(t *testing.T) {
	raw0 := []byte("needle one\r\nplain\r\n")
	raw1 := []byte("needle two\r\n")
	v := &View{FontSize: 15, Background: 0x101010}
	s, win := openImageSessionAt(t, v, 400, 200, 1, raw0, raw1)
	awaitImageText(t, s, win, "READY0")
	if err := s.Find("needle"); err != nil {
		t.Fatal(err)
	}
	_, total := finishSearch(t, s, win)
	if total != 1 {
		t.Fatalf("initial total = %d, want 1", total)
	}
	if err := s.Text("go\n", false); err != nil {
		t.Fatal(err)
	}
	awaitImageText(t, s, win, "READY1")
	_, total = finishSearch(t, s, win)
	if total != 2 {
		t.Fatalf("total after new output = %d, want 2", total)
	}
	spans := s.SearchSpans(50, 9)
	if len(spans) != 2 {
		t.Fatalf("spans after output = %+v, want 2", spans)
	}
	// The initial match stays selected; the new output adds an unselected match.
	var sel, normal int
	for _, sp := range spans {
		if sp.Selected {
			sel++
		} else {
			normal++
		}
	}
	if sel != 1 || normal != 1 {
		t.Fatalf("selected=%d normal=%d, want one each", sel, normal)
	}
}

func TestSearchAboveSelectionAndBelowAboveTextImage(t *testing.T) {
	raw := []byte("needle one\r\nneedle two\r\n")
	v := &View{FontSize: 15, Background: 0x101010, Selection: 0x00ffff}
	s, win := openImageSessionAt(t, v, 400, 200, 1, raw, []byte("\x1b[1;1H"))
	awaitImageText(t, s, win, "READY0")
	if err := s.Find("needle"); err != nil {
		t.Fatal(err)
	}
	finishSearch(t, s, win)
	// Select the whole first line: the search highlight must cover the selected
	// match cells while non-match selected cells keep the selection color.
	if err := s.Pointer(vt.MousePress, vt.ButtonLeft, 0, 1, v.cellH/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Pointer(vt.MouseMotion, vt.ButtonNone, 0, 9*v.cellW-1, v.cellH/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Pointer(vt.MouseRelease, vt.ButtonLeft, 0, 9*v.cellW-1, v.cellH/2); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if s.Selection() == "" {
		t.Fatal("user selection was not made")
	}
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	at := func(x, y int) [3]uint8 {
		r, g, b, _ := img.At(x, y).RGBA()
		return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
	}
	if got := at(int(b.X+1), int(b.Y+1)); got != [3]uint8{0xff, 0xe0, 0x82} {
		t.Fatalf("selected match highlight = %v, want search yellow over selection", got)
	}
	if got := at(int(b.X+7*cw+1), int(b.Y+1)); got != [3]uint8{0x00, 0xff, 0xff} {
		t.Fatalf("non-match selected cell = %v, want selection cyan", got)
	}
	// The newest match on the next row is the selected one (orange).
	if got := at(int(b.X+1), int(b.Y+ch+1)); got != [3]uint8{0xf2, 0xa5, 0x7e} {
		t.Fatalf("selected match highlight = %v, want orange", got)
	}
}

func TestSearchHighlightWideAndAboveImageOrder(t *testing.T) {
	// Wide prefix: the match begins at column 2 (the wide char takes 0 and 1).
	script := "printf '中needle\\r\\n'; cat"
	v := &View{FontSize: 15, Background: 0x101010}
	win := openViewSession(t, v, script)
	s := v.Session
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(s.Contents(), "needle") {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("wide output missing")
		}
		time.Sleep(time.Millisecond)
	}
	if err := s.Find("needle"); err != nil {
		t.Fatal(err)
	}
	finishSearch(t, s, win)
	spans := s.SearchSpans(50, 9)
	if len(spans) != 1 || spans[0].X0 != 2 || spans[0].X1 != 7 {
		t.Fatalf("wide match spans = %+v, want columns 2..7", spans)
	}
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	b := v.InnerBounds()
	cw, _ := v.CellSize()
	r, g, bb, _ := img.At(int(b.X+2*cw+1), int(b.Y+1)).RGBA()
	got := [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bb >> 8)}
	want := [3]uint8{0xf2, 0xa5, 0x7e} // the only match is selected
	if got != want {
		t.Fatalf("wide match highlight = %v, want %v", got, want)
	}
	// Searching the wide character itself highlights both its columns.
	if err := s.Find("中"); err != nil {
		t.Fatal(err)
	}
	finishSearch(t, s, win)
	spans = s.SearchSpans(50, 9)
	if len(spans) != 1 || spans[0].X0 != 0 || spans[0].X1 != 1 {
		t.Fatalf("wide-char spans = %+v, want columns 0..1", spans)
	}
	img, err = win.Image()
	if err != nil {
		t.Fatal(err)
	}
	r, g, bb, _ = img.At(int(b.X+cw+1), int(b.Y+1)).RGBA()
	got = [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bb >> 8)}
	if got != want {
		t.Fatalf("wide char tail highlight = %v, want %v", got, want)
	}
	win.Close()

	// A z>=0 image is above text and match highlights, as Ghostty layers it.
	raw := []byte("\x1b[1;1Hneedle one\x1b[1;1H")
	raw = append(raw, kittyBytes(32, 7, 2, 2, solidPixels(2, 2, 255, 0, 0, 255), ",C=1,z=0,c=6,r=1")...)
	raw = append(raw, []byte("\x1b[3;1H")...)
	v2 := &View{FontSize: 15, Background: 0x101010}
	s2, win2 := openImageSessionAt(t, v2, 400, 200, 1, raw, []byte("\x1b[1;1H"))
	awaitImageText(t, s2, win2, "READY0")
	if err := s2.Find("needle"); err != nil {
		t.Fatal(err)
	}
	finishSearch(t, s2, win2)
	if err := win2.Frame(); err != nil {
		t.Fatal(err)
	}
	img2, err := win2.Image()
	if err != nil {
		t.Fatal(err)
	}
	b2 := v2.InnerBounds()
	r, g, bb, _ = img2.At(int(b2.X+1), int(b2.Y+1)).RGBA()
	got = [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bb >> 8)}
	if got != [3]uint8{255, 0, 0} {
		t.Fatalf("z=0 image over search highlight pixel = %v, want red", got)
	}
}
