package termview

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestWheelRowDelta(t *testing.T) {
	cases := []struct {
		name       string
		delta      float32
		cellHeight float32
		precise    bool
		multiplier float32
		unit       wheelUnit
		want       float32
	}{
		{"linux XCB notch", 48, 16, false, 1, wheelUnitLinux, 3},
		{"linux XCB negative notch", -48, 16, false, 1, wheelUnitLinux, -3},
		{"linux GTK X11 notch", 48, 32, false, 1, wheelUnitLinux, 3},
		{"linux GTK Wayland notch", 48, 16, false, 1, wheelUnitLinux, 3},
		{"linux two notches", 96, 16, false, 1, wheelUnitLinux, 6},
		{"linux multiplier 2", 48, 16, false, 2, wheelUnitLinux, 6},
		{"linux multiplier half", 48, 16, false, .5, wheelUnitLinux, 1.5},
		{"darwin one notch", 10, 16, false, 1, wheelUnitDarwin, 3},
		{"darwin negative notch", -10, 16, false, 1, wheelUnitDarwin, -3},
		{"darwin three notches", 30, 16, false, 1, wheelUnitDarwin, 9},
		{"darwin multiplier 2", 10, 16, false, 2, wheelUnitDarwin, 6},
		{"windows three lines", 48, 16, false, 1, wheelUnitWindows, 3},
		{"windows one line", 16, 16, false, 1, wheelUnitWindows, 1},
		{"windows five lines", 80, 16, false, 1, wheelUnitWindows, 5},
		{"windows five lines multiplier 2", 80, 16, false, 2, wheelUnitWindows, 10},
		{"windows negative", -32, 16, false, 1, wheelUnitWindows, -2},
		{"precise distance", 40, 20, true, 1, wheelUnitLinux, 2},
		{"precise precision half", 40, 20, true, .5, wheelUnitDarwin, 1},
		{"precise multiplier 2", 40, 32, true, 2, wheelUnitWindows, 2.5},
		{"zero", 0, 20, false, 1, wheelUnitLinux, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := wheelRowDelta(tc.delta, tc.cellHeight, tc.precise, tc.multiplier, tc.unit); math.Abs(float64(got-tc.want)) > 1e-5 {
				t.Errorf("wheelRowDelta(%v, %v, %v, %v, %+v) = %v, want %v", tc.delta, tc.cellHeight, tc.precise, tc.multiplier, tc.unit, got, tc.want)
			}
		})
	}
}

func TestWheelUnitForPlatform(t *testing.T) {
	if wheelUnitFor("linux") != wheelUnitLinux {
		t.Fatal("linux wheel unit does not match XCB/GTK 48 DIP per notch")
	}
	if wheelUnitFor("darwin") != wheelUnitDarwin {
		t.Fatal("darwin wheel unit does not match AppKit 10 DIP per notch")
	}
	if wheelUnitFor("windows") != wheelUnitWindows {
		t.Fatal("windows wheel unit does not match Win32 16 DIP per line")
	}
}

func TestPageScrollRows(t *testing.T) {
	cases := []struct {
		pages        float32
		viewportRows int
		want         float32
		steps        int
	}{
		{1, 24, 23, 1},
		{-1, 24, -23, -1},
		{2, 24, 46, 2},
		{-2, 24, -46, -2},
		{1, 1, 1, 1},
		{0.1, 5, 1, 1},
		{-0.1, 5, -1, -1},
	}
	for _, tc := range cases {
		if got := float32(pageScrollRows(tc.pages, tc.viewportRows)); math.Abs(float64(got-tc.want)) > 1e-5 {
			t.Errorf("pageScrollRows(%v, %d) = %v, want %v", tc.pages, tc.viewportRows, got, tc.want)
		}
		if got := pageScrollSteps(tc.pages); got != tc.steps {
			t.Errorf("pageScrollSteps(%v) = %d, want %d", tc.pages, got, tc.steps)
		}
	}
}

func TestLocalFontZoom(t *testing.T) {
	v := &View{FontSize: 16}
	other := &View{FontSize: 16}
	if v.EffectiveFontSize() != 16 || other.EffectiveFontSize() != 16 {
		t.Fatal("initial font sizes are not the baseline")
	}
	if !v.ZoomFont(1) || v.EffectiveFontSize() != 17 {
		t.Fatalf("zoom in = %v, want 17", v.EffectiveFontSize())
	}
	if !v.ZoomFont(2) || v.EffectiveFontSize() != 19 {
		t.Fatalf("zoom by two = %v, want 19", v.EffectiveFontSize())
	}
	if other.EffectiveFontSize() != 16 {
		t.Fatalf("another view changed with local zoom: %v", other.EffectiveFontSize())
	}
	if !v.ResetFontZoom() || v.EffectiveFontSize() != 16 {
		t.Fatalf("reset = %v, want 16", v.EffectiveFontSize())
	}
	if v.ResetFontZoom() {
		t.Fatal("resetting an unzoomed view reported a change")
	}
	if !v.ZoomFont(-100) || v.EffectiveFontSize() != 1 {
		t.Fatalf("minimum font size = %v, want 1", v.EffectiveFontSize())
	}
	if v.ZoomFont(-1) {
		t.Fatal("zoom below the minimum reported a change")
	}
	v.SetBaseFontSize(20)
	if v.EffectiveFontSize() != 20 {
		t.Fatalf("changed base size = %v, want 20 with the local offset reset", v.EffectiveFontSize())
	}
	if !v.ZoomFont(2) || v.EffectiveFontSize() != 22 {
		t.Fatalf("zoom after base change = %v, want 22", v.EffectiveFontSize())
	}
	v.SetBaseFontSize(20)
	if v.EffectiveFontSize() != 22 {
		t.Fatalf("unchanged base reset the zoom to %v, want 22", v.EffectiveFontSize())
	}
}

func TestScrollCellHeightTracksEffectiveFont(t *testing.T) {
	v := &View{FontSize: 16, LineHeight: 1.2, cellH: 19, renderedFontSize: 16, cursor: gfx.Rect{Height: 19}}
	if got := v.scrollCellHeight(); got != 19 {
		t.Fatalf("baseline cell height = %v, want 19", got)
	}
	v.ZoomFont(1)
	// Paint would round 17*1.2 = 20.4 to 20; precise scrolling must already
	// use 20 before the next frame instead of the stale 19 DIP cursor.
	if got := v.scrollCellHeight(); got != 20 {
		t.Fatalf("zoomed cell height = %v, want 20", got)
	}
	// A changed line height is applied immediately instead of reusing the
	// previous painted cell height.
	v.LineHeight = 1.5
	if got := v.scrollCellHeight(); got != 26 { // round(17*1.5)=25.5 -> 26
		t.Fatalf("line-height cell height = %v, want 26", got)
	}
	// With no line-height override the rendered metrics are only reused when
	// face, weight and font size all still match.
	v2 := &View{FontSize: 16, Weight: 400, Face: gfx.MonoSystem, cellH: 19, cursor: gfx.Rect{Height: 22}, renderedFontSize: 16, renderedWeight: 400, renderedFace: gfx.MonoSystem}
	if got := v2.scrollCellHeight(); got != 19 {
		t.Fatalf("matching metric cell height = %v, want 19", got)
	}
	// A changed face or weight with LineHeight==0 does not reuse the cached
	// cell height of the old metrics; it uses the latest cursor row height
	// until the next paint measures the new font.
	v2.Face = gfx.MonoClassic
	if got := v2.scrollCellHeight(); got != 22 {
		t.Fatalf("changed face height = %v, want 22", got)
	}
	v2.Face = gfx.MonoSystem
	v2.Weight = 700
	if got := v2.scrollCellHeight(); got != 22 {
		t.Fatalf("changed weight height = %v, want 22", got)
	}
}
