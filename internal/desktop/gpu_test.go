//go:build linux || darwin

package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"vivaterm/internal/store"
	"vivaterm/internal/sys"
)

func TestGPUAccelerationEnv(t *testing.T) {
	cases := []struct {
		name    string
		setting string
		current string
		want    string
		change  bool
	}{
		{"auto leaves unset", "auto", "", "", false},
		{"off sets one", "off", "", "1", true},
		{"off keeps explicit zero", "off", "0", "", false},
		{"off keeps explicit one", "off", "1", "", false},
		{"auto keeps env", "auto", "1", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := gpuAccelerationEnv(store.Settings{GPUAcceleration: tc.setting}, tc.current)
			if got != tc.want || ok != tc.change {
				t.Fatalf("gpuAccelerationEnv(%q,%q) = %q,%v; want %q,%v", tc.setting, tc.current, got, ok, tc.want, tc.change)
			}
		})
	}
}

func TestOpenStartupWindowAppliesGPUAcceleration(t *testing.T) {
	cases := []struct {
		name    string
		setting string
		env     string
		want    string
	}{
		{"auto", "auto", "", ""},
		{"off", "off", "", "1"},
		{"off keeps explicit zero", "off", "0", "0"},
		{"off keeps explicit one", "off", "1", "1"},
		{"auto keeps explicit", "auto", "1", "1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			// Restores the process environment when the subtest ends, even
			// when applyGPUAcceleration writes VIVA_SOFTWARE_RENDERING.
			t.Setenv("VIVA_SOFTWARE_RENDERING", tc.env)
			cfg := store.Default()
			cfg.Language = "en"
			cfg.ConfirmClose = store.ConfirmNever
			cfg.GPUAcceleration = tc.setting
			path, err := sys.SettingsPath()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			data, err := store.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := sys.WriteSettings(data); err != nil {
				t.Fatal(err)
			}
			w, err := openStartupWindow("", []string{"/bin/sh", "-c", "cat"})
			if err != nil {
				t.Fatal(err)
			}
			w.Close()
			if got := os.Getenv("VIVA_SOFTWARE_RENDERING"); got != tc.want {
				t.Fatalf("VIVA_SOFTWARE_RENDERING = %q, want %q", got, tc.want)
			}
		})
	}
}
