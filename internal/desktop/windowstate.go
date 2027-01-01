package desktop

import (
	"encoding/json"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/sys"
)

// windowState is the window's place, size and maximized state, kept in
// window-state.json beside settings.json in the format the MyGo version wrote.
type windowState struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized,omitempty"`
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
func (w *Window) frameChanged(frame gfx.Rect) {
	w.state.X = int(frame.X)
	w.state.Y = int(frame.Y)
	w.state.Width = int(frame.Width)
	w.state.Height = int(frame.Height)
	if time.Since(w.stateWritten) >= 200*time.Millisecond {
		w.flushState()
	}
}

func (w *Window) maximizedChanged(maximized bool) {
	w.state.Maximized = maximized
	w.flushState()
}

func (w *Window) flushState() {
	if !w.state.valid() && w.state.Width == 0 && w.state.Height == 0 {
		return
	}
	saveWindowState(w.state)
	w.stateWritten = time.Now()
}

// windowConfig applies the saved geometry to the initial Viva configuration.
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
