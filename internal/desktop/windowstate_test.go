package desktop

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/sys"
)

func isolateWindowStateDir(t *testing.T) {
	t.Helper()
	base := t.TempDir()
	// XDG_CONFIG_HOME covers Linux/macOS; LOCALAPPDATA covers Windows.
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("LOCALAPPDATA", base)
}

func TestWindowStateJSONOldNewAndUnknownFields(t *testing.T) {
	isolateWindowStateDir(t)
	// Old file: no fullscreen field -> false.
	if err := sys.WriteWindowState([]byte("{\"main\":{\"x\":120,\"y\":80,\"width\":800,\"height\":500,\"maximized\":true}}")); err != nil {
		t.Fatal(err)
	}
	old := loadWindowState()
	wantOld := windowState{X: 120, Y: 80, Width: 800, Height: 500, Maximized: true}
	if old != wantOld {
		t.Fatalf("old state = %+v, want %+v", old, wantOld)
	}

	// New file: lowercase fullscreen plus legacy/unknown fields are ignored.
	if err := sys.WriteWindowState([]byte("{\"main\":{\"x\":2286,\"y\":57,\"width\":900,\"height\":600,\"maximized\":true,\"fullscreen\":true,\"unknown\":42,\"pixelX\":4000,\"pixelWidth\":1575}}")); err != nil {
		t.Fatal(err)
	}
	loaded := loadWindowState()
	want := windowState{X: 2286, Y: 57, Width: 900, Height: 600, Maximized: true, Fullscreen: true}
	if loaded != want {
		t.Fatalf("new state = %+v, want %+v", loaded, want)
	}
	saveWindowState(loaded)
	data, ok, err := sys.ReadWindowState()
	if err != nil || !ok {
		t.Fatalf("read saved state: %v ok=%v", err, ok)
	}
	var raw map[string]map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	main := raw["main"]
	for _, key := range []string{"x", "y", "width", "height", "maximized", "fullscreen"} {
		if _, ok := main[key]; !ok {
			t.Errorf("saved state missing %q: %s", key, data)
		}
	}
	for _, key := range []string{"unknown", "pixelX", "pixelWidth", "fullScreen"} {
		if _, ok := main[key]; ok {
			t.Errorf("saved state kept unknown/legacy field %q: %s", key, data)
		}
	}
	if got := loadWindowState(); got != loaded {
		t.Errorf("round-trip = %+v, want %+v", got, loaded)
	}

	// False flags are omitted, keeping old readers/defaults compatible.
	data, err = json.Marshal(windowState{X: 10, Y: 20, Width: 800, Height: 600})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "fullscreen") || strings.Contains(string(data), "maximized") {
		t.Errorf("false flags were written: %s", data)
	}
}

func TestWindowStateExactKeysIgnoreLegacyCaseVariants(t *testing.T) {
	isolateWindowStateDir(t)
	cases := []string{
		`{"main":{"x":10,"y":20,"width":800,"height":600,"fullScreen":true}}`,
		`{"main":{"x":10,"y":20,"width":800,"height":600,"FullScreen":true}}`,
		`{"main":{"x":10,"y":20,"width":800,"height":600,"FULLSCREEN":true}}`,
		`{"main":{"x":10,"y":20,"width":800,"height":600,"Maximized":true,"Width":999}}`,
	}
	for _, raw := range cases {
		if err := sys.WriteWindowState([]byte(raw)); err != nil {
			t.Fatal(err)
		}
		got := loadWindowState()
		if got.Fullscreen {
			t.Errorf("case variant populated Fullscreen from %s: %+v", raw, got)
		}
		if got.Maximized {
			t.Errorf("case variant Maximized was read from %s: %+v", raw, got)
		}
		if got.X != 10 || got.Y != 20 || got.Width != 800 || got.Height != 600 {
			t.Errorf("exact fields from %s = %+v", raw, got)
		}
		saveWindowState(got)
		data, ok, err := sys.ReadWindowState()
		if err != nil || !ok {
			t.Fatalf("read saved state: %v ok=%v", err, ok)
		}
		if strings.Contains(string(data), "fullScreen") || strings.Contains(string(data), "FullScreen") || strings.Contains(string(data), "FULLSCREEN") || strings.Contains(string(data), "fullscreen") {
			t.Errorf("saving after %s wrote a fullscreen key: %s", raw, data)
		}
	}
	// Legacy physical pixel fields are ignored and never written.
	if err := sys.WriteWindowState([]byte(`{"main":{"x":10,"y":20,"width":800,"height":600,"pixelX":4000,"pixelY":100,"pixelWidth":1575,"pixelHeight":1050}}`)); err != nil {
		t.Fatal(err)
	}
	got := loadWindowState()
	want := windowState{X: 10, Y: 20, Width: 800, Height: 600}
	if got != want {
		t.Fatalf("pixel fields changed state: %+v, want %+v", got, want)
	}
	saveWindowState(got)
	data, _, err := sys.ReadWindowState()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(data)), "pixel") {
		t.Errorf("saved legacy pixel fields: %s", data)
	}
}

func TestWindowStateTypeErrorFallsBackToZero(t *testing.T) {
	isolateWindowStateDir(t)
	for _, raw := range []string{
		`{"main":{"x":10,"width":"800"}}`,
		`{"main":{"fullscreen":"yes"}}`,
		`{"main":[]}`,
		`{"main":{"x":10,"width":800.5}}`,
	} {
		if err := sys.WriteWindowState([]byte(raw)); err != nil {
			t.Fatal(err)
		}
		if got := loadWindowState(); got != (windowState{}) {
			t.Errorf("type-error state %s = %+v, want zero", raw, got)
		}
	}
}

func TestWindowStateMissingAndDamagedFallback(t *testing.T) {
	isolateWindowStateDir(t)
	if got := loadWindowState(); got != (windowState{}) {
		t.Errorf("missing state = %+v, want zero", got)
	}
	if err := sys.WriteWindowState([]byte("{")); err != nil {
		t.Fatal(err)
	}
	if got := loadWindowState(); got != (windowState{}) {
		t.Errorf("damaged state = %+v, want zero", got)
	}
}

func TestWindowMaximizeSupportedPlatforms(t *testing.T) {
	if windowMaximizeSupported("darwin") {
		t.Error("macOS maximized windows are not supported by Viva")
	}
	for _, goos := range []string{"windows", "linux"} {
		if !windowMaximizeSupported(goos) {
			t.Errorf("%s maximized windows should be supported", goos)
		}
	}
}

func TestRestoreFullscreenSuccessAndFailure(t *testing.T) {
	isolateWindowStateDir(t)
	// Success: request made, floating bounds untouched, maximized preserved.
	w := &Window{state: windowState{X: 100, Y: 80, Width: 900, Height: 600, Maximized: true, Fullscreen: true}}
	called := false
	w.restoreFullscreen(func(fullscreen bool) error {
		called = true
		if !fullscreen {
			t.Error("restore asked for false instead of true")
		}
		return nil
	})
	if !called || !w.fullscreen || !w.state.Fullscreen || !w.state.Maximized {
		t.Fatalf("restore success: called=%v live=%v state=%+v", called, w.fullscreen, w.state)
	}
	if w.state.X != 100 || w.state.Y != 80 || w.state.Width != 900 || w.state.Height != 600 {
		t.Errorf("restore changed floating bounds: %+v", w.state)
	}

	// Failure: log with vivaterm prefix, clear fullscreen, keep floating bounds
	// and maximized, and never panic.
	fail := &Window{state: windowState{X: 40, Y: 50, Width: 800, Height: 500, Maximized: true, Fullscreen: true}}
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	fail.restoreFullscreen(func(bool) error { return errors.New("fullscreen unsupported") })
	if fail.fullscreen || fail.state.Fullscreen || !fail.state.Maximized {
		t.Fatalf("failed restore state: live=%v state=%+v", fail.fullscreen, fail.state)
	}
	if fail.state.X != 40 || fail.state.Y != 50 || fail.state.Width != 800 || fail.state.Height != 500 {
		t.Errorf("failed restore changed floating bounds: %+v", fail.state)
	}
	if out := buf.String(); !strings.Contains(out, "vivaterm: restore fullscreen: fullscreen unsupported") {
		t.Errorf("failure log = %q, want vivaterm prefix and error", out)
	}
	if saved := loadWindowState(); saved.Fullscreen || !saved.Maximized || saved.Width != 800 || saved.Height != 500 {
		t.Errorf("failed restore persisted state = %+v, want windowed maximized bounds", saved)
	}

	// Nothing is requested when windowed or when bounds are invalid; an invalid
	// fullscreen marker is cleared and persisted without panicking.
	calls := 0
	windowed := &Window{state: windowState{X: 1, Y: 2, Width: 300, Height: 200}}
	windowed.restoreFullscreen(func(bool) error { calls++; return nil })
	invalid := &Window{state: windowState{X: 5, Y: 6, Width: 0, Height: 0, Maximized: true, Fullscreen: true}}
	invalid.restoreFullscreen(func(bool) error { calls++; return nil })
	if calls != 0 {
		t.Errorf("restore called %d times for windowed/invalid states", calls)
	}
	if invalid.fullscreen || invalid.state.Fullscreen || !invalid.state.Maximized {
		t.Errorf("invalid fullscreen marker not cleared cleanly: live=%v state=%+v", invalid.fullscreen, invalid.state)
	}
	if saved := loadWindowState(); saved.Fullscreen || !saved.Maximized {
		t.Errorf("invalid fullscreen correction not persisted: %+v", saved)
	}
}

func TestFullscreenKeepsFloatingBoundsAndCloseRestart(t *testing.T) {
	isolateWindowStateDir(t)
	w := &Window{}
	w.frameChanged(gfx.Rect{X: 100, Y: 80, Width: 900, Height: 600})
	w.fullscreenChanged(true)
	if !w.state.Fullscreen || !w.fullscreen {
		t.Fatalf("fullscreen state = live %v state %+v", w.fullscreen, w.state)
	}
	// Screen-sized frame while fullscreen must not replace floating bounds.
	w.frameChanged(gfx.Rect{X: 0, Y: 0, Width: 2560, Height: 1440})
	if w.state.X != 100 || w.state.Y != 80 || w.state.Width != 900 || w.state.Height != 600 {
		t.Fatalf("fullscreen frame replaced floating bounds: %+v", w.state)
	}
	w.Close()
	saved := loadWindowState()
	if !saved.Fullscreen || saved.X != 100 || saved.Y != 80 || saved.Width != 900 || saved.Height != 600 {
		t.Fatalf("saved fullscreen state = %+v", saved)
	}
	// Restart: config restores floating bounds (fullscreen is requested after
	// creation by restoreFullscreen).
	restarted := &Window{state: saved}
	cfg := restarted.windowConfig(app.Config{})
	if cfg.Width != 900 || cfg.Height != 600 || cfg.Origin == nil || cfg.Origin.X != 100 || cfg.Origin.Y != 80 {
		t.Fatalf("restart config = %dx%d origin=%+v", cfg.Width, cfg.Height, cfg.Origin)
	}
	called := false
	restarted.restoreFullscreen(func(fullscreen bool) error {
		called = fullscreen
		return nil
	})
	if !called {
		t.Fatal("restart did not request fullscreen")
	}
	// Leaving fullscreen restores the saved windowed floating bounds.
	restarted.fullscreenChanged(false)
	restarted.frameChanged(gfx.Rect{X: 100, Y: 80, Width: 900, Height: 600})
	restarted.Close()
	if got := loadWindowState(); got.Fullscreen || got.Width != 900 || got.Height != 600 {
		t.Fatalf("post-fullscreen state = %+v", got)
	}
}

func TestMaximizedFullscreenCombinationKeepsFloatingBounds(t *testing.T) {
	isolateWindowStateDir(t)
	w := &Window{}
	w.frameChanged(gfx.Rect{X: 100, Y: 80, Width: 900, Height: 600})
	if !windowMaximizeSupported(runtime.GOOS) {
		// macOS ignores Config.Maximized and never calls OnMaximize; our state
		// must not claim it.
		w.maximizedChanged(true)
		if w.maximized || w.state.Maximized {
			t.Fatalf("unsupported maximize was recorded: live=%v state=%+v", w.maximized, w.state)
		}
		return
	}
	w.maximizedChanged(true)
	if !w.maximized || !w.state.Maximized {
		t.Fatalf("maximize not recorded: live=%v state=%+v", w.maximized, w.state)
	}
	w.frameChanged(gfx.Rect{X: 0, Y: 0, Width: 1920, Height: 1080})
	if w.state.X != 100 || w.state.Y != 80 || w.state.Width != 900 || w.state.Height != 600 {
		t.Fatalf("maximized frame replaced floating bounds: %+v", w.state)
	}
	// Enter fullscreen from maximized; a platform restore notification during
	// the transition must keep the pre-fullscreen maximized flag.
	w.fullscreenChanged(true)
	w.maximizedChanged(false)
	if !w.state.Maximized || !w.state.Fullscreen {
		t.Fatalf("fullscreen lost maximized combination: %+v", w.state)
	}
	w.frameChanged(gfx.Rect{X: 0, Y: 0, Width: 2560, Height: 1440})
	if w.state.X != 100 || w.state.Width != 900 {
		t.Fatalf("fullscreen frame replaced floating bounds: %+v", w.state)
	}
	// Leaving fullscreen keeps the maximized flag until the platform reports
	// the restored state; Viva restores the previous placement (maximized).
	w.fullscreenChanged(false)
	if w.state.Fullscreen || !w.state.Maximized {
		t.Fatalf("exit fullscreen state = %+v, want fullscreen=false maximized=true", w.state)
	}
	w.maximizedChanged(false)
	w.frameChanged(gfx.Rect{X: 120, Y: 90, Width: 920, Height: 620})
	if w.state.X != 120 || w.state.Y != 90 || w.state.Width != 920 || w.state.Height != 620 || w.state.Maximized || w.state.Fullscreen {
		t.Fatalf("restored windowed state = %+v", w.state)
	}
	w.Close()
	if got := loadWindowState(); got != (windowState{X: 120, Y: 90, Width: 920, Height: 620}) {
		t.Fatalf("saved windowed state = %+v", got)
	}
}

func TestWindowStateFullscreenWithMaximizedConfig(t *testing.T) {
	isolateWindowStateDir(t)
	if !windowMaximizeSupported(runtime.GOOS) {
		t.Skip("macOS cannot restore maximized state through Viva")
	}
	w := &Window{state: windowState{X: 50, Y: 60, Width: 800, Height: 500, Maximized: true, Fullscreen: true}}
	cfg := w.windowConfig(app.Config{})
	if !cfg.Maximized || cfg.Width != 800 || cfg.Height != 500 || cfg.Origin == nil || cfg.Origin.X != 50 || cfg.Origin.Y != 60 {
		t.Fatalf("combined config = max=%v %dx%d origin=%+v", cfg.Maximized, cfg.Width, cfg.Height, cfg.Origin)
	}
}

func TestWindowStateLogicalMixedDPICoordinatesRoundTrip(t *testing.T) {
	isolateWindowStateDir(t)
	// Viva Frame/Origin are logical pixels; a window on a scaled monitor may
	// have coordinates like these. They round-trip unchanged, and no fabricated
	// physical pixel fields are written.
	w := &Window{state: windowState{X: 2286, Y: 57, Width: 900, Height: 600}}
	w.Close()
	saved := loadWindowState()
	if saved.X != 2286 || saved.Y != 57 || saved.Width != 900 || saved.Height != 600 {
		t.Fatalf("logical coordinates round-trip = %+v", saved)
	}
	data, _, err := sys.ReadWindowState()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "pixel") || strings.Contains(string(data), "Pixel") {
		t.Errorf("saved physical pixel fields: %s", data)
	}
}
