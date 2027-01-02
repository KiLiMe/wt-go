// Package termview paints Ghostty cells and routes Viva events to a session.
package termview

import (
	"math"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/vt"
)

// LinkSettings are the link switches the settings hold, copied into the view
// so that termview does not depend on the store.
type LinkSettings struct {
	Open    bool
	Program bool
	URL     bool
	Path    bool
	Hover   bool
}

type View struct {
	Background         uint32
	Face               gfx.MonoFace
	Weight, LineHeight float32
	Selection          uint32
	Session            *terminal.Session
	FontSize           float32
	ScrollMultiplier   float32
	Opacity            float32
	MinimumContrast    float32
	CopyOnSelect       bool
	Links              LinkSettings
	PointerText        bool
	// RightClick and RightClickPriority are copied from the settings when the
	// terminal is made: they are the tab's own pointer policy, as the docs say
	// a new tab takes them.
	RightClick         string
	RightClickPriority bool
	PaddingColor       string
	PaddingX, PaddingY float32
	// StartDir is where the pane started, the fallback directory for a
	// relative path link when the shell reported none.
	StartDir string
	// OnOpenLink receives a link the user clicked: "program", "url" or
	// "path", the link text, and the directory to resolve a relative path in.
	OnOpenLink func(kind, link, dir string)

	bounds             gfx.Rect
	paneBounds         gfx.Rect
	cursor             gfx.Rect
	wheel              float32
	wheelX             float32
	zoomWheel          float32
	scrollZoom         bool
	err                error
	cellW, cellH       float32
	renderedFontSize   float32
	renderedLineHeight float32
	renderedFace       gfx.MonoFace
	renderedWeight     float32
	scale              float32
	textCache          []cachedTextRow
	textBuilds         uint64
	textOwner          uint32
	foreground         vt.RGB
	colorsSet          bool
	preedit            app.TextState
	pointerX, pointerY float32
	pointerIn          bool
	pointerMods        gfx.Modifiers
	pressed, moved     bool
	pressX, pressY     float32
	keysDown           map[keyPress]int
	fontZoom           float32
	hoverKind          string
	hoverText          string
	hoverRow           int
	hoverStart         int
	hoverEnd           int
	hoverSegments      []linkSegment
	hoverActive        bool
	barHeld            bool
	barSwallowRelease  bool
	barGrab            float32
	barHover           bool
	ticking            bool
	tickAt             time.Duration

	// Cursor blink state. blinkStart is on the frame clock, so a static
	// canvas without a clock never advances and never asks for frames.
	blinkStart   time.Duration
	blinkFocused bool
	blinkHidden  bool
	blinkPending bool

	// Inline Kitty graphics state, kept across frames: the visible
	// placements, bitmaps by image id and generation, virtual placements,
	// placeholder runs, and counters for tests.
	images       []shownImage
	imageCache   map[uint32]*cachedImage
	imageSession *terminal.Session
	virtual      map[uint32][]virtualImage
	holders      [][]holderRun
	imageBuilds  int
}

func (v *View) Config(inv *app.Invalidator) app.Config {
	if v.FontSize <= 0 {
		v.FontSize = 15
	}
	return app.Config{Title: "vivaterm", Width: 960, Height: 600, Invalidator: inv, Paint: v.paint, OnKey: v.Key, TextInput: v.Text, OnScroll: v.Scroll}
}

// EffectiveFontSize is the configured base size plus this terminal's temporary
// zoom offset. Zooming never changes the persisted settings.
func (v *View) EffectiveFontSize() float32 {
	base := v.FontSize
	if base <= 0 {
		base = 15
	}
	return max(base+v.fontZoom, 1)
}

// SetBaseFontSize applies the settings font size. A changed baseline resets
// the local zoom offset, like the legacy terminal's SetFont.
func (v *View) SetBaseFontSize(size float32) {
	if v.FontSize == size {
		return
	}
	v.FontSize = size
	v.fontZoom = 0
}

// ZoomFont adds steps to this terminal's local font size and reports whether
// the effective size changed. Sizes stop at 1 DIP, matching the legacy view.
func (v *View) ZoomFont(steps int) bool {
	if steps == 0 {
		return false
	}
	base := v.FontSize
	if base <= 0 {
		base = 15
	}
	next := max(v.EffectiveFontSize()+float32(steps), 1)
	if next-base == v.fontZoom {
		return false
	}
	v.fontZoom = next - base
	return true
}

// ResetFontZoom returns this terminal to the settings font size.
func (v *View) ResetFontZoom() bool {
	if v.fontZoom == 0 {
		return false
	}
	v.fontZoom = 0
	return true
}

func (v *View) paint(c *gfx.Canvas, size gfx.Size) {
	bounds := gfx.Rect{Width: size.Width, Height: size.Height}
	id := gfx.Item(1)
	c.HitWithOptions(id, bounds, "Terminal", gfx.HitOptions{Role: gfx.RoleTerminal, Cursor: v.Cursor()})
	c.RequestFocusOnce(id)
	if e, ok := c.PointerOn(id); ok {
		if v.Pointer(e) {
			c.Consume()
		}
		c.RequestFrame()
	}
	v.Paint(c, bounds, true)
}

// CellSize is the cell advance the last frame drew with.
func (v *View) CellSize() (width, height float32) { return v.cellW, v.cellH }

// InnerBounds is the grid rectangle inside the pane's padding.
func (v *View) InnerBounds() gfx.Rect { return v.bounds }

func (v *View) opacity() float32 {
	if v.Opacity <= 0 {
		return 1
	}
	if v.Opacity > 1 {
		return 1
	}
	return v.Opacity
}

func (v *View) fade(c gfx.Color) gfx.Color {
	if o := v.opacity(); o < 1 {
		c.Alpha *= o
	}
	return c
}

func (v *View) Paint(c *gfx.Canvas, bounds gfx.Rect, focused bool) {
	if !focused {
		v.ClearPreedit()
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	// The pane fills its whole room; the grid is inset by the padding setting.
	inner := bounds
	inner.X += v.PaddingX
	inner.Y += v.PaddingY
	inner.Width -= 2 * v.PaddingX
	inner.Height -= 2 * v.PaddingY
	if inner.Width <= 0 || inner.Height <= 0 {
		c.Fill(bounds, v.fade(gfx.RGB24(v.Background)))
		return
	}
	v.bounds = inner
	v.paneBounds = bounds
	c.Clip(bounds)
	defer c.Unclip()
	fontSize := v.EffectiveFontSize()
	v.renderedFontSize = fontSize
	v.renderedLineHeight = v.LineHeight
	v.renderedFace = v.Face
	v.renderedWeight = v.Weight
	w, h := c.MonoCellSize(fontSize, v.Face)
	if v.LineHeight > 0 {
		h = max(1, float32(math.Round(float64(fontSize*v.LineHeight))))
	}
	v.cellW, v.cellH = w, h
	v.scale = validScale(c.SnapScale())
	cols, rows := max(1, int(inner.Width/w)), max(1, int(inner.Height/h))
	cw, ch := v.cellPixels()
	err := v.Session.Resize(cols, rows, cw, ch)
	v.advanceAutoscroll(c, focused)
	frame, frameErr := v.Session.Frame()
	if err == nil {
		err = frameErr
	}
	v.updateHover(cols, rows)
	if err != nil {
		v.err = err
	} else {
		v.cursor = v.draw(c, frame, inner, bounds, w, h, focused)
	}
	if v.err != nil {
		c.Fill(bounds, v.fade(gfx.RGB24(v.Background)))
	}
	if v.err != nil || v.Session.Ended() {
		msg := "[process exited]"
		if v.err != nil {
			msg = v.err.Error()
		}
		line := gfx.Rect{X: inner.X, Y: inner.Y + inner.Height - h, Width: inner.Width, Height: h}
		c.Fill(line, v.fade(gfx.RGB24(0x323640)))
		c.Label(msg, line, gfx.TextStyle{Size: fontSize, Color: v.fade(gfx.RGB24(0xffffff))})
	}
}

// validScale keeps a finite positive display scale, falling back to 1 for
// zero, negative, NaN or infinite values.
func validScale(scale float32) float32 {
	if !(scale > 0) || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		return 1
	}
	return scale
}

// renderScale is the canvas display scale, defaulting to 1 when the canvas
// has no pixel scale (or before the first paint).
func (v *View) renderScale() float32 { return validScale(v.scale) }

// cellPixels is the device-pixel cell size handed to Ghostty, the PTY and
// the mouse encoder; Viva lays cells out in logical pixels.
func (v *View) cellPixels() (int, int) {
	s := v.renderScale()
	return max(1, int(math.Round(float64(v.cellW*s)))), max(1, int(math.Round(float64(v.cellH*s))))
}

func color(rgb vt.RGB) gfx.Color { return gfx.RGB(rgb.R, rgb.G, rgb.B) }

func resolve(c vt.Color, palette *[256]vt.RGB, fallback vt.RGB) vt.RGB {
	switch c.Kind {
	case 1:
		return palette[c.Index]
	case 2:
		return c.RGB
	}
	return fallback
}

// adjustContrast moves fg toward white or black until it reads on bg at the
// minimum ratio. A zero minimum leaves every color as the program painted it.
func adjustContrast(fg, bg gfx.Color, min float32) gfx.Color {
	if min <= 0 || ratio(fg, bg) >= float64(min) {
		return fg
	}
	target := gfx.RGB(255, 255, 255)
	if luminanceOf(bg) > .5 {
		target = gfx.RGB(0, 0, 0)
	}
	low, high := float32(0), float32(1)
	best := target
	for range 12 {
		mid := (low + high) / 2
		try := fg.Mix(target, mid)
		if ratio(try, bg) >= float64(min) {
			best = try
			high = mid
		} else {
			low = mid
		}
	}
	best.Alpha = fg.Alpha
	return best
}

func ratio(a, b gfx.Color) float64 {
	la, lb := luminanceOf(a), luminanceOf(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + .05) / (lb + .05)
}

func luminanceOf(c gfx.Color) float64 {
	lin := func(v float32) float64 {
		f := float64(v)
		if f <= .04045 {
			return f / 12.92
		}
		return math.Pow((f+.055)/1.055, 2.4)
	}
	return .2126*lin(c.Red) + .7152*lin(c.Green) + .0722*lin(c.Blue)
}

// cursorBlinkPeriod is one half-cycle of the cursor blink, as main's 600ms.
const cursorBlinkPeriod = 600 * time.Millisecond

// padSpan is a run of adjacent cells with the same background, in columns.
// cursor marks an inverse-video cell, which is how a program draws its own
// cursor: it stays inside its cell rather than extending into the padding.
type padSpan struct {
	x0, x1 int
	c      vt.RGB
	cursor bool
}

// padRow is a row's background spans and whether every cell has a background
// of its own, other than the default. PaddingExtend only extends filled rows,
// PaddingExtendAlways extends every row.
type padRow struct {
	filled bool
	spans  []padSpan
}
