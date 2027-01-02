//go:build linux || darwin

package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/layout"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

const opacitySchemeName = "OpacityTest"

func opacitySettings(opacity float64) store.Settings {
	cfg := store.Default()
	cfg.Language = "en"
	cfg.Theme = opacitySchemeName
	cfg.ColorScheme = opacitySchemeName
	cfg.BackgroundOpacity = opacity
	cfg.ConfirmClose = store.ConfirmNever
	cfg.Padding = store.Padding{X: 12, Y: 8}
	pal := make([]string, 16)
	for i := range pal {
		pal[i] = "#000000"
	}
	pal[1] = "#cc2244"
	pal[2] = "#22cc44"
	cfg.Schemes = []store.Scheme{{
		Name: opacitySchemeName, Background: "#204060", Foreground: "#f0f0f0",
		Cursor: "#ff0000", Selection: "#cc3300", Palette: pal,
	}}
	return cfg
}

const opacityScript = "stty raw -echo 2>/dev/null || true; printf '\\033[?25l\\033[2J\\033[H'; printf 'READY\\r\\n'; printf '\\033[3;1H\\033[41m  \\033[0m'; cat"

type opacityProbe struct {
	w         *Window
	s         *headless.Session
	pixels    map[string][3]uint8
	textAlpha float32
	tabOff    [2]int
}

func b5Pixels(t *testing.T, cfg store.Settings, tabOff [2]int) opacityProbe {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openTest(t, cfg, "/bin/sh", "-c", opacityScript)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return view != nil && strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatalf("shell never printed READY: %q", view.Session.Contents())
	}
	_ = s.Frame()
	_ = s.Frame()
	img, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	at := func(x, y int) [3]uint8 {
		c := img.RGBAAt(x, y)
		return [3]uint8{c.R, c.G, c.B}
	}
	pixels := map[string][3]uint8{
		"titlebar": at(300, 2),
		"terminal": at(int(b.X+cw*10+cw/2), int(b.Y+ch*5+ch/2)),
		"cell":     at(int(b.X+cw/2), int(b.Y+ch*2+ch/2)),
		"padding":  at(3, int(b.Y+ch/2)),
	}
	activeTab := w.stripGeom.tabs[0].rect
	if tabOff[0] > 0 && tabOff[1] > 0 &&
		int(activeTab.X)+tabOff[0] < int(activeTab.X+activeTab.Width) &&
		int(activeTab.Y)+tabOff[1] < int(activeTab.Y+activeTab.Height) {
		pixels["activeTab"] = at(int(activeTab.X)+tabOff[0], int(activeTab.Y)+tabOff[1])
	} else {
		for y := int(activeTab.Y + 1); y < int(activeTab.Y+activeTab.Height-1) && tabOff[0] == 0; y++ {
			for x := int(activeTab.X + 30); x < int(activeTab.X+activeTab.Width-20); x++ {
				if at(x, y) == [3]uint8{0x20, 0x40, 0x60} {
					tabOff = [2]int{x - int(activeTab.X), y - int(activeTab.Y)}
					pixels["activeTab"] = at(x, y)
					break
				}
			}
		}
	}
	var textAlpha float32
	for _, tx := range s.Snapshot().Texts {
		if tx.Value == "READY" {
			textAlpha = tx.Style.Color.Alpha
			break
		}
	}
	if textAlpha == 0 {
		t.Fatal("terminal text did not appear in Snapshot.Texts")
	}
	return opacityProbe{w: w, s: s, pixels: pixels, textAlpha: textAlpha, tabOff: tabOff}
}

func approxPixel(got, want [3]uint8, tol int) bool {
	for i := 0; i < 3; i++ {
		d := int(got[i]) - int(want[i])
		if d < 0 {
			d = -d
		}
		if d > tol {
			return false
		}
	}
	return true
}

func scaledPixel(base [3]uint8, opacity float64) [3]uint8 {
	return [3]uint8{
		uint8(float64(base[0])*opacity + 0.5),
		uint8(float64(base[1])*opacity + 0.5),
		uint8(float64(base[2])*opacity + 0.5),
	}
}

func TestWindowOpacitySingleLayerAcrossRegions(t *testing.T) {
	base := b5Pixels(t, opacitySettings(1), [2]int{})
	defer func() { base.s.Close(); base.w.Close() }()
	if base.textAlpha != 1 {
		t.Fatalf("opaque text alpha = %v, want 1", base.textAlpha)
	}
	if base.pixels["terminal"] != [3]uint8{0x20, 0x40, 0x60} {
		t.Fatalf("opaque terminal bg = %v, want 32,64,96", base.pixels["terminal"])
	}
	if base.pixels["cell"] != [3]uint8{0xcc, 0x22, 0x44} {
		t.Fatalf("opaque cell bg = %v, want cc,22,44", base.pixels["cell"])
	}
	if base.tabOff[0] == 0 {
		t.Fatal("did not find a blank pixel inside the active tab pill")
	}
	baseImg, err := base.s.Image()
	if err != nil {
		t.Fatal(err)
	}
	tab := base.w.stripGeom.tabs[0].rect
	stripColor := base.pixels["titlebar"]
	activeColor := [3]uint8{0x20, 0x40, 0x60}
	regions := map[string][2]int{}
	find := func(name string, x0, x1, y0, y1 int, target [3]uint8) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				c := baseImg.RGBAAt(x, y)
				if [3]uint8{c.R, c.G, c.B} == target {
					regions[name] = [2]int{x, y}
					return
				}
			}
		}
		t.Fatalf("baseline did not contain %v in %s region", target, name)
	}
	cx := int(tab.X + tab.Width/2)
	left, right := int(tab.X), int(tab.X+tab.Width)
	top, bottom := int(tab.Y), int(tab.Y+tab.Height)
	find("active_tab_top", cx-12, cx+12, top+1, top+6, activeColor)
	find("active_tab_bottom13", cx-12, cx+12, bottom-12, bottom-2, activeColor)
	find("active_tab_center", cx-12, cx+12, int(tab.Y)+13, int(tab.Y)+18, activeColor)
	find("corner_tl_outside", left, left+8, top, top+8, stripColor)
	find("corner_tr_outside", right-8, right, top, top+8, stripColor)
	find("corner_bl_inside", left, left+8, bottom-8, bottom, activeColor)
	find("corner_br_inside", right-8, right, bottom-8, bottom, activeColor)
	// Every pixel of the four corner squares must scale linearly too; an
	// overlapping anti-aliased layer would show up as a non-linear remainder.
	cornerOffsets := map[string][2]int{}
	for _, corner := range []struct {
		name   string
		x0, x1 int
		y0, y1 int
	}{
		{"tl", left, left + 8, top, top + 8},
		{"tr", right - 8, right, top, top + 8},
		{"bl", left, left + 8, bottom - 8, bottom},
		{"br", right - 8, right, bottom - 8, bottom},
	} {
		for y := corner.y0; y < corner.y1; y++ {
			for x := corner.x0; x < corner.x1; x++ {
				cornerOffsets[corner.name+fmt.Sprintf("_%d_%d", x-corner.x0, y-corner.y0)] = [2]int{x - left, y - top}
			}
		}
	}
	for _, opacity := range []float64{.5, .3} {
		probe := b5Pixels(t, opacitySettings(opacity), base.tabOff)
		if !probe.w.transparentActive {
			t.Fatalf("opacity %v: transparency not active", opacity)
		}
		for name, baseColor := range base.pixels {
			want := scaledPixel(baseColor, opacity)
			if got := probe.pixels[name]; !approxPixel(got, want, 2) {
				t.Errorf("opacity %v %s = %v, want %v (single layer, base %v)", opacity, name, got, want, baseColor)
			}
		}
		if wantAlpha := float32(opacity); probe.textAlpha < wantAlpha-0.001 || probe.textAlpha > wantAlpha+0.001 {
			t.Errorf("opacity %v terminal text alpha = %v, want %v", opacity, probe.textAlpha, wantAlpha)
		}
		img, err := probe.s.Image()
		if err != nil {
			t.Fatal(err)
		}
		at := func(x, y int) [3]uint8 {
			c := img.RGBAAt(x, y)
			return [3]uint8{c.R, c.G, c.B}
		}
		for name, pt := range regions {
			x, y := pt[0], pt[1]
			c := baseImg.RGBAAt(x, y)
			want := scaledPixel([3]uint8{c.R, c.G, c.B}, opacity)
			if got := at(x, y); !approxPixel(got, want, 2) {
				t.Errorf("opacity %v %s at (%d,%d) = %v, want %v (base %v)", opacity, name, x, y, got, want, [3]uint8{c.R, c.G, c.B})
			}
		}
		for name, off := range cornerOffsets {
			x, y := left+off[0], top+off[1]
			c := baseImg.RGBAAt(x, y)
			want := scaledPixel([3]uint8{c.R, c.G, c.B}, opacity)
			if got := at(x, y); !approxPixel(got, want, 3) {
				t.Errorf("opacity %v corner %s at (%d,%d) = %v, want %v (base %v)", opacity, name, x, y, got, want, [3]uint8{c.R, c.G, c.B})
			}
		}
		probe.s.Close()
		probe.w.Close()
	}
}

func TestTransparentCallbackFallbackAndRestore(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := opacitySettings(.5)
	w, err := Open(cfg, []string{"/bin/sh", "-c", opacityScript})
	if errors.Is(err, os.ErrNotExist) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	forceOpaque := true
	config := w.Config()
	config.WindowTransparency = func() bool {
		return !forceOpaque && w.opacity(w.settings.BackgroundOpacity) < 1
	}
	s, err := headless.Open(config, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell never printed READY")
	}
	s.Frame()
	s.Frame()
	if w.transparentActive || w.effectiveOpacity() != 1 {
		t.Fatalf("inactive transparency should draw opaque: active=%v effective=%v", w.transparentActive, w.effectiveOpacity())
	}
	if w.settings.BackgroundOpacity != .5 || w.ui.background.Alpha != 1 || view.Opacity != 1 {
		t.Fatalf("fallback mutated opacity state: setting=%v ui=%v view=%v",
			w.settings.BackgroundOpacity, w.ui.background.Alpha, view.Opacity)
	}
	if note := w.backgroundOpacityNote(); note != locales.BackgroundOpacityInactive() {
		t.Fatalf("inactive opacity note = %q, want %q", note, locales.BackgroundOpacityInactive())
	}
	w.openAbout()
	s.Frame()
	if !s.HasText(locales.AboutTransparencyInactive()) {
		t.Fatal("About did not explain inactive window transparency")
	}
	w.closeAbout()
	s.Frame()
	sample := func() [3]uint8 {
		img, err := s.Image()
		if err != nil {
			t.Fatal(err)
		}
		b := view.InnerBounds()
		cw, ch := view.CellSize()
		c := img.RGBAAt(int(b.X+cw*10+cw/2), int(b.Y+ch*5+ch/2))
		return [3]uint8{c.R, c.G, c.B}
	}
	if got := sample(); !approxPixel(got, [3]uint8{0x20, 0x40, 0x60}, 2) {
		t.Fatalf("inactive fallback terminal bg = %v, want opaque 32,64,96", got)
	}
	forceOpaque = false
	s.Frame()
	s.Frame()
	if !w.transparentActive || w.effectiveOpacity() != .5 || w.settings.BackgroundOpacity != .5 {
		t.Fatalf("restore failed: active=%v effective=%v setting=%v", w.transparentActive, w.effectiveOpacity(), w.settings.BackgroundOpacity)
	}
	if got := sample(); !approxPixel(got, [3]uint8{16, 32, 48}, 2) {
		t.Fatalf("restored terminal bg = %v, want translucent 16,32,48", got)
	}
	if note := w.backgroundOpacityNote(); note != locales.BackgroundOpacityNote() {
		t.Fatalf("active opacity note = %q, want %q", note, locales.BackgroundOpacityNote())
	}
	forceOpaque = true
	s.Frame()
	s.Frame()
	if w.transparentActive || w.settings.BackgroundOpacity != .5 || w.effectiveOpacity() != 1 {
		t.Fatalf("second fallback state: active=%v setting=%v effective=%v", w.transparentActive, w.settings.BackgroundOpacity, w.effectiveOpacity())
	}
	if got := sample(); !approxPixel(got, [3]uint8{0x20, 0x40, 0x60}, 2) {
		t.Fatalf("second fallback terminal bg = %v, want opaque", got)
	}
}

func TestTransparencyStateLogsActiveAndFallbackOnce(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openTest(t, opacitySettings(.5), "/bin/sh", "-c", opacityScript)
	defer func() { s.Close(); w.Close() }()
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell never printed READY")
	}
	_ = s.Frame()
	if !w.transparentActive {
		t.Fatal("headless opacity window did not activate transparency")
	}
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	// Inactive fallback (no compositor) is logged once, then active and the
	// fallback again when the state changes; repeated identical callbacks stay
	// quiet.
	w.transparentChanged(false)
	w.transparentChanged(false)
	w.transparentChanged(true)
	w.transparentChanged(true)
	w.transparentChanged(false)
	out := buf.String()
	wantInactive := "vivaterm: transparency inactive: compositor could not composite the window, drawing opaque (backgroundOpacity=0.50)"
	wantActive := "vivaterm: transparency active (backgroundOpacity=0.50)"
	if got := strings.Count(out, wantInactive); got != 2 {
		t.Errorf("inactive log count = %d, want 2 in %q", got, out)
	}
	if got := strings.Count(out, wantActive); got != 1 {
		t.Errorf("active log count = %d, want 1 in %q", got, out)
	}
	if strings.Contains(out, "vivaterm: viva") {
		t.Errorf("transparency log must be an application log, not Viva diagnostics: %q", out)
	}

	// A compositor that reports false while the window is already opaque
	// (the initial state) still logs the fallback once.
	buf.Reset()
	w.transparentActive = false
	w.transparencyLogged = false
	w.transparencyLoggedOn = false
	w.transparentChanged(false)
	if got := strings.Count(buf.String(), wantInactive); got != 1 {
		t.Errorf("initial inactive fallback log count = %d, want 1: %q", got, buf.String())
	}
}

func TestTransparencyStateNotLoggedWhenOpaque(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openTest(t, opacitySettings(1), "/bin/sh", "-c", opacityScript)
	defer func() { s.Close(); w.Close() }()
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell never printed READY")
	}
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	w.transparentChanged(false)
	w.transparentChanged(true)
	if buf.Len() != 0 {
		t.Errorf("opaque setting logged transparency state: %q", buf.String())
	}
}

func TestOpacityLiveThemeSchemeTabsAndPanes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := opacitySettings(1)
	cfg.Schemes = append(cfg.Schemes, store.Scheme{
		Name: "OpacityTest2", Background: "#804020", Foreground: "#00ff00",
		Cursor: "#ffffff", Selection: "#00ffff",
		Palette: cfg.Schemes[0].Palette,
	})
	w, s := openTest(t, cfg, "/bin/sh", "-c", opacityScript)
	defer func() { s.Close(); w.Close() }()
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell never printed READY")
	}
	s.Frame()
	s.Frame()
	terminalPx := func() [3]uint8 {
		img, err := s.Image()
		if err != nil {
			t.Fatal(err)
		}
		b := view.InnerBounds()
		cw, ch := view.CellSize()
		c := img.RGBAAt(int(b.X+cw*10+cw/2), int(b.Y+ch*5+ch/2))
		return [3]uint8{c.R, c.G, c.B}
	}
	w.settings.BackgroundOpacity = .5
	w.apply(w.settings)
	s.Frame()
	s.Frame()
	if got := terminalPx(); !approxPixel(got, [3]uint8{16, 32, 48}, 2) {
		t.Fatalf("live .5 terminal bg = %v, want 16,32,48", got)
	}
	w.settings.ColorScheme = "OpacityTest2"
	w.apply(w.settings)
	s.Frame()
	if got := terminalPx(); !approxPixel(got, scaledPixel([3]uint8{0x80, 0x40, 0x20}, .5), 2) {
		t.Fatalf("scheme switch terminal bg = %v, want .5 of 80,40,20", got)
	}
	w.settings.Theme = "light"
	w.apply(w.settings)
	s.Frame()
	img, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	stripBase := gfx.LightTheme().Card
	wantStrip := [3]uint8{
		uint8(stripBase.Red*255*.5 + 0.5),
		uint8(stripBase.Green*255*.5 + 0.5),
		uint8(stripBase.Blue*255*.5 + 0.5),
	}
	px := img.RGBAAt(300, 2)
	if got := [3]uint8{px.R, px.G, px.B}; !approxPixel(got, wantStrip, 2) {
		t.Fatalf("theme switch titlebar = %v, want %v", got, wantStrip)
	}
	// Multi-tab and split panes keep one background layer per pane.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w2, s2 := openTest(t, opacitySettings(.5), "/bin/sh", "-c", opacityScript)
	defer func() { s2.Close(); w2.Close() }()
	v2 := w2.active()
	if !pumpUntil(t, s2, func() bool { return strings.Contains(v2.Session.Contents(), "READY") }) {
		t.Fatal("second window did not print READY")
	}
	s2.Frame()
	if err := w2.openTab(w2.defaultProfile); err != nil {
		t.Fatal(err)
	}
	s2.Frame()
	if err := w2.split(layout.SideBySide); err != nil {
		t.Fatal(err)
	}
	s2.Frame()
	img2, err := s2.Image()
	if err != nil {
		t.Fatal(err)
	}
	tab := w2.tabs.Tabs[w2.tabs.Active]
	for _, place := range tab.Layout(w2.room).Panes {
		x := int(place.Rect.X + place.Rect.W/2)
		y := int(place.Rect.Y + place.Rect.H/2)
		px := img2.RGBAAt(x, y)
		got := [3]uint8{px.R, px.G, px.B}
		if !approxPixel(got, [3]uint8{16, 32, 48}, 2) {
			t.Errorf("split pane %+v background = %v, want .5 terminal bg 16,32,48", place.Rect, got)
		}
	}
}

func TestActiveTabClippedAndScrolledOffOpacity(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := opacitySettings(.5)
	w, s := openTest(t, cfg, "/bin/sh", "-c", opacityScript)
	defer func() { s.Close(); w.Close() }()
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell never printed READY")
	}
	addDummyTabs(w, "T1", "T2", "T3", "T4", "T5", "T6", "T7", "T8", "T9", "T10", "T11", "T12")
	s.Frame()
	s.Frame()
	surface := w.chrome().surface
	wantStrip := [3]uint8{
		uint8(surface.Red*255*surface.Alpha + .5),
		uint8(surface.Green*255*surface.Alpha + .5),
		uint8(surface.Blue*255*surface.Alpha + .5),
	}
	wantActive := scaledPixel([3]uint8{0x20, 0x40, 0x60}, .5)
	sample := func(x, y int) [3]uint8 {
		img, err := s.Image()
		if err != nil {
			t.Fatal(err)
		}
		c := img.RGBAAt(x, y)
		return [3]uint8{c.R, c.G, c.B}
	}
	// Partially clip the active tab on the left: its clipped edge must be
	// straight active background while the exposed strip stays one layer.
	g := w.stripGeom
	active := g.tabs[0].rect
	scroll := (active.X - g.viewport.X) + active.Width - 20
	if scroll > w.tabStrip.maxScroll {
		t.Fatalf("test setup scroll %v exceeds max %v", scroll, w.tabStrip.maxScroll)
	}
	w.tabStrip.scroll = scroll
	w.tabStrip.reveal = 0
	s.Frame()
	g = w.stripGeom
	active = g.tabs[0].rect
	v := intersectRect(intersectRect(active, g.viewport), gfx.Rect{Width: 960, Height: stripHeight})
	if !(active.X < g.viewport.X-1 && active.X+active.Width > g.viewport.X+10 && v.Width > 10) {
		t.Fatalf("active tab was not partially clipped: active=%+v viewport=%+v", active, g.viewport)
	}
	ax := int(g.viewport.X + 2)
	ay := int(g.viewport.Y + 3)
	if got := sample(ax, ay); !approxPixel(got, wantActive, 2) {
		t.Errorf("clipped left edge active pixel = %v, want straight active %v", got, wantActive)
	}
	sx := int(g.viewport.X + v.Width + 8)
	if got := sample(sx, ay); !approxPixel(got, wantStrip, 2) {
		t.Errorf("strip right of clipped active = %v, want %v", got, wantStrip)
	}
	// Scroll the active tab fully out of the viewport: the strip surface must
	// fill the whole bar with no active pill and no transparent hole.
	scroll = w.tabStrip.scroll + (w.stripGeom.viewport.X - w.stripGeom.tabs[0].rect.X) + w.stripGeom.tabs[0].rect.Width + 80
	if scroll > w.tabStrip.maxScroll {
		t.Fatalf("test setup full scroll %v exceeds max %v", scroll, w.tabStrip.maxScroll)
	}
	w.tabStrip.scroll = scroll
	w.tabStrip.reveal = 0
	s.Frame()
	g = w.stripGeom
	if g.tabs[0].rect.X+g.tabs[0].rect.Width >= g.viewport.X {
		t.Fatalf("active tab still visible: active=%+v viewport=%+v", g.tabs[0].rect, g.viewport)
	}
	if got := sample(int(g.viewport.X+g.viewport.Width/2), int(g.viewport.Y+2)); !approxPixel(got, wantStrip, 2) {
		t.Errorf("scrolled-off strip pixel = %v, want %v", got, wantStrip)
	}
}

func TestOpacityFractionalPaneRemainders(t *testing.T) {
	for _, opacity := range []float64{1, .5, .3} {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := opacitySettings(opacity)
		w, s := openTest(t, cfg, "/bin/sh", "-c", opacityScript)
		view := w.active()
		if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
			t.Fatal("shell never printed READY")
		}
		if err := s.Resize(935, 577); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		if err := w.split(layout.SideBySide); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		s.Frame()
		img, err := s.Image()
		if err != nil {
			t.Fatal(err)
		}
		tab := w.tabs.Tabs[w.tabs.Active]
		want := scaledPixel([3]uint8{0x20, 0x40, 0x60}, opacity)
		checkedRight, checkedBottom := false, false
		for _, place := range tab.Layout(w.room).Panes {
			v := w.views.Get(place.Node.ID)
			if v == nil {
				t.Fatal("split pane has no view")
			}
			b := v.InnerBounds()
			cw, ch := v.CellSize()
			cols, rows := int(b.Width/cw), int(b.Height/ch)
			remW, remH := b.Width-float32(cols)*cw, b.Height-float32(rows)*ch
			sample := func(x, y float32) [3]uint8 {
				c := img.RGBAAt(int(x), int(y))
				return [3]uint8{c.R, c.G, c.B}
			}
			if remW > 0.5 {
				checkedRight = true
				got := sample(b.X+float32(cols)*cw+remW/2, b.Y+ch*2+ch/2)
				if !approxPixel(got, want, 2) {
					t.Errorf("opacity %v pane %+v right remainder = %v, want %v", opacity, place.Rect, got, want)
				}
			}
			if remH > 0.5 {
				checkedBottom = true
				got := sample(b.X+cw*2+cw/2, b.Y+float32(rows)*ch+remH/2)
				if !approxPixel(got, want, 2) {
					t.Errorf("opacity %v pane %+v bottom remainder = %v, want %v", opacity, place.Rect, got, want)
				}
			}
		}
		if !checkedRight || !checkedBottom {
			t.Fatalf("test setup did not produce both remainders: right=%v bottom=%v", checkedRight, checkedBottom)
		}
		s.Close()
		w.Close()
	}
}
