package desktop

import (
	"encoding/json"
	"log"
	"runtime"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/sys"
)

// windowState is the window's floating place and size, plus whether it was
// maximized/fullscreen, kept in window-state.json beside settings.json.
//
// Coordinates use Viva's cross-platform unit: logical pixels from the primary
// display's top-left corner (Window.Frame / Config.Origin). Viva does not
// expose reliable physical-pixel bounds for an ordinary window, so the legacy
// MyGo pixelX/pixelY/pixelWidth/pixelHeight fields are neither written nor
// read; across displays with different scales Viva's logical coordinates are
// only an approximate position. Unknown or legacy fields in the app-owned file
// are ignored and dropped by the next save.
type windowState struct {
	X          int  `json:"x"`
	Y          int  `json:"y"`
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	Maximized  bool `json:"maximized,omitempty"`
	Fullscreen bool `json:"fullscreen,omitempty"`
}

// UnmarshalJSON reads only the exact lowercase keys this version defines.
// encoding/json's default struct matching is case-insensitive, which would let
// the legacy MyGo "fullScreen" field populate Fullscreen; exact-key parsing
// keeps old/unknown fields ignored (ADR-110's clean switch). A type error is
// returned so loadWindowState still falls back to zero.
func (s *windowState) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*s = windowState{}
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	next := windowState{}
	decode := func(key string, dst any) error {
		raw, ok := fields[key]
		if !ok {
			return nil
		}
		return json.Unmarshal(raw, dst)
	}
	for _, field := range []struct {
		key string
		dst any
	}{
		{"x", &next.X},
		{"y", &next.Y},
		{"width", &next.Width},
		{"height", &next.Height},
		{"maximized", &next.Maximized},
		{"fullscreen", &next.Fullscreen},
	} {
		if err := decode(field.key, field.dst); err != nil {
			return err
		}
	}
	*s = next
	return nil
}

type windowStates map[string]windowState

// loadWindowState reads the saved main window state. A missing or damaged file
// yields zero, which opens the default centered window.
func loadWindowState() windowState {
	data, ok, err := sys.ReadWindowState()
	if err != nil || !ok {
		return windowState{}
	}
	var states windowStates
	if err := json.Unmarshal(data, &states); err != nil {
		return windowState{}
	}
	return states["main"]
}

func (s windowState) valid() bool {
	return s.Width > 0 && s.Height > 0
}

// saveWindowState writes the state atomically, preserving no other window's
// entry: vivaterm has one main window. A failure is not allowed to break the
// window, since the geometry is a convenience.
func saveWindowState(s windowState) {
	data, err := json.MarshalIndent(windowStates{"main": s}, "", "  ")
	if err != nil {
		return
	}
	_ = sys.WriteWindowState(append(data, '\n'))
}

// frameChanged records a live move or resize. Writes are throttled so a window
// drag does not write the file on every pixel, and Close flushes the last one.
// While maximized or fullscreen, the screen-sized frame never replaces the
// saved floating bounds.
func (w *Window) frameChanged(frame gfx.Rect) {
	if w.maximized || w.fullscreen {
		return
	}
	w.state.X = int(frame.X)
	w.state.Y = int(frame.Y)
	w.state.Width = int(frame.Width)
	w.state.Height = int(frame.Height)
	if time.Since(w.stateWritten) >= 200*time.Millisecond {
		w.flushState()
	}
}

// windowMaximizeSupported reports whether Viva can apply and report a
// maximized window on this platform. Viva v0.7.2 ignores Config.Maximized and
// never invokes OnMaximize on macOS; fullscreen is reported there separately.
func windowMaximizeSupported(goos string) bool { return goos != "darwin" }

func (w *Window) maximizedChanged(maximized bool) {
	if !windowMaximizeSupported(runtime.GOOS) {
		return
	}
	if w.fullscreen {
		// Entering fullscreen from a maximized window can make the platform
		// report a restore; keep the pre-fullscreen maximized state so leaving
		// fullscreen restores it.
		return
	}
	w.maximized = maximized
	if w.state.Maximized != maximized {
		w.state.Maximized = maximized
		w.flushState()
	}
}

func (w *Window) fullscreenChanged(fullscreen bool) {
	w.fullscreen = fullscreen
	if w.state.Fullscreen != fullscreen {
		w.state.Fullscreen = fullscreen
		w.flushState()
	}
}

// restoreFullscreen asks Viva to enter fullscreen after the window exists.
// Viva has no Config.Fullscreen, so this is called immediately after
// OpenWindow. A failure is logged with the vivaterm.log prefix and the window
// continues windowed; the saved fullscreen flag is cleared.
func (w *Window) restoreFullscreen(setFullscreen func(bool) error) {
	if !w.state.Fullscreen {
		return
	}
	if !w.state.valid() {
		// No floating bounds to restore to: drop the invalid fullscreen marker
		// so it cannot linger in the saved file.
		w.clearFullscreenMarker()
		return
	}
	if setFullscreen == nil {
		return
	}
	if err := setFullscreen(true); err != nil {
		log.Printf("vivaterm: restore fullscreen: %v", err)
		w.clearFullscreenMarker()
		return
	}
	// Suppress frame updates during the asynchronous transition so a
	// screen-sized frame cannot overwrite the floating bounds.
	w.fullscreen = true
}

// clearFullscreenMarker removes fullscreen without touching the saved floating
// bounds or maximized flag, and persists the correction even when the old
// bounds are invalid.
func (w *Window) clearFullscreenMarker() {
	w.fullscreen = false
	w.state.Fullscreen = false
	if w.state.valid() {
		w.flushState()
		return
	}
	saveWindowState(w.state)
	w.stateWritten = time.Now()
}

func (w *Window) flushState() {
	if !w.state.valid() && w.state.Width == 0 && w.state.Height == 0 {
		return
	}
	saveWindowState(w.state)
	w.stateWritten = time.Now()
}

// windowConfig applies the saved geometry to the initial Viva configuration.
// Viva can open maximized from Config, but fullscreen is requested after the
// window is created (restoreFullscreen).
func (w *Window) windowConfig(c app.Config) app.Config {
	c.Width, c.Height = 960, 600
	if w.state.valid() {
		c.Width, c.Height = w.state.Width, w.state.Height
		origin := gfx.Point{X: float32(w.state.X), Y: float32(w.state.Y)}
		c.Origin = &origin
		c.Maximized = w.state.Maximized
	}
	return c
}
