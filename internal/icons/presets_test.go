package icons_test

import (
	"testing"

	"vivaterm/internal/icons"
	"vivaterm/internal/profile"
)

func TestPresetsMatchProfileKeysAndAreMultiColor(t *testing.T) {
	presets := profile.Presets()
	if len(presets) != 12 {
		t.Fatalf("profile presets = %d, want 12", len(presets))
	}
	for _, p := range presets {
		icon, ok := icons.Preset(p.Key)
		if !ok {
			t.Fatalf("icons.Preset(%q) missing", p.Key)
		}
		if len(icon.Layers) < 2 {
			t.Fatalf("%s: %d layers, want a multi-color icon", p.Key, len(icon.Layers))
		}
		colors := map[[3]uint8]bool{}
		for _, layer := range icon.Layers {
			if layer.Gradient != nil {
				colors[[3]uint8{uint8(layer.Gradient.From.Red * 255), uint8(layer.Gradient.From.Green * 255), uint8(layer.Gradient.From.Blue * 255)}] = true
				colors[[3]uint8{uint8(layer.Gradient.To.Red * 255), uint8(layer.Gradient.To.Green * 255), uint8(layer.Gradient.To.Blue * 255)}] = true
			} else {
				colors[[3]uint8{uint8(layer.Fill.Red * 255), uint8(layer.Fill.Green * 255), uint8(layer.Fill.Blue * 255)}] = true
			}
		}
		if len(colors) < 2 {
			t.Fatalf("%s: only %d color(s)", p.Key, len(colors))
		}
	}
}
