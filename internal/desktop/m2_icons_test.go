//go:build linux || darwin

package desktop

import (
	"image"
	"testing"

	"vivaterm/internal/action"
	"vivaterm/internal/profile"
	"vivaterm/locales"
)

func regionHasPalette(t *testing.T, img *image.RGBA, x, y, w, h float32, wants [][3]uint8) bool {
	t.Helper()
	found := make([]bool, len(wants))
	x0, y0 := int(x), int(y)
	x1, y1 := min(int(x+w), img.Bounds().Dx()), min(int(y+h), img.Bounds().Dy())
	for py := max(0, y0); py < y1; py++ {
		for px := max(0, x0); px < x1; px++ {
			c := img.RGBAAt(px, py)
			for i, want := range wants {
				if absInt(int(c.R)-int(want[0])) <= 24 && absInt(int(c.G)-int(want[1])) <= 24 && absInt(int(c.B)-int(want[2])) <= 24 {
					found[i] = true
				}
			}
		}
	}
	for i, ok := range found {
		if !ok {
			t.Fatalf("region %v..%v missing color %v", [2]int{x0, y0}, [2]int{x1, y1}, wants[i])
		}
	}
	return true
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestProfilePresetIconsDrawColors(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := testProfileSettings()
	cfg.Language = "en"
	cfg.Profiles[0].Icon = "bash:ubuntu"
	w, s := openDefaultProfile(t, cfg)
	tab := w.tabs.Tabs[0]
	itemID, _ := w.tabControlIDs(tab)
	n, ok := nodeWithID(s, itemID)
	if !ok {
		t.Fatal("tab control not found")
	}
	img, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	if !regionHasPalette(t, img, n.Bounds.X+5, 12, 26, 26, [][3]uint8{{0x5e, 0x27, 0x50}, {0xe9, 0x54, 0x20}}) {
		t.Fatalf("tab preset mark lacks purple/orange colors near %+v", n.Bounds)
	}

	w.dispatch(action.Settings, false)
	s.Frame()
	clickSetting(t, s, w, locales.Profiles())
	var gnu profile.Preset
	for _, p := range profile.Presets() {
		if p.Key == "bash:gnu" {
			gnu = p
		}
	}
	label := gnu.Shape + " · " + gnu.Name
	if !scrollTo(s, w, label) {
		t.Fatal("preset chip not reachable")
	}
	s.Frame()
	chip, ok := settingNode(s, label)
	if !ok {
		t.Fatal("preset chip not found")
	}
	img, err = s.Image()
	if err != nil {
		t.Fatal(err)
	}
	if !regionHasPalette(t, img, chip.Bounds.X, chip.Bounds.Y, chip.Bounds.Width, chip.Bounds.Height, [][3]uint8{{0x3e, 0x47, 0x4f}, {0x4e, 0xaa, 0x25}}) {
		t.Fatalf("settings preset chip lacks GNU palette near %+v", chip.Bounds)
	}
}
