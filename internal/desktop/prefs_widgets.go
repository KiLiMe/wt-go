package desktop

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"

	"wtgo/internal/icons"
	"wtgo/internal/palette"
	"wtgo/internal/profile"
	"wtgo/internal/store"
	"wtgo/locales"
)

type pageCtx struct {
	w      *Window
	c      *gfx.Canvas
	t      chrome
	p      *preferences
	x, y   float32
	width  float32
	scroll float32
	body   gfx.Rect
	cards  []gfx.Rect
	rows   map[string]float32
	maxY   float32
}

func (pg *pageCtx) drawPage() {
	pg.rows = map[string]float32{}
	pg.y = pg.body.Y - pg.scroll
	switch pg.p.page {
	case pageGeneral:
		pg.generalPage()
	case pageInteraction:
		pg.interactionPage()
	case pageAppearance:
		pg.appearancePage()
	case pageProfiles:
		pg.profilesPage()
	case pageActions:
		pg.actionsPage()
	case pageAdvanced:
		pg.advancedPage()
	}
}

func (pg *pageCtx) section(title string, body func()) {
	if title != "" {
		pg.c.Label(title, gfx.Rect{X: pg.x, Y: pg.y, Width: pg.width, Height: 20}, gfx.TextStyle{Size: 12, Weight: 600, Color: pg.t.muted})
		pg.y += 24
	}
	start := pg.y
	body()
	end := pg.y
	if end > start {
		pg.cards = append(pg.cards, gfx.Rect{X: pg.x, Y: start, Width: pg.width, Height: end - start})
	}
	pg.y = end + 14
	pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)
}

func (pg *pageCtx) field(key, title, note string, control func(r gfx.Rect)) float32 {
	inline := pg.width >= 560
	rowH := float32(64)
	if note == "" {
		rowH = 52
	}
	if !inline {
		rowH += 40
	}
	row := gfx.Rect{X: pg.x, Y: pg.y, Width: pg.width, Height: rowH}
	pg.reveal(key, row)
	wordW := row.Width - 32
	var cr gfx.Rect
	if inline {
		controlW := min(float32(300), row.Width*.46)
		cr = gfx.Rect{X: row.X + row.Width - controlW - 16, Y: row.Y + (rowH-34)/2, Width: controlW, Height: 34}
		wordW = row.Width - controlW - 48
	} else {
		cr = gfx.Rect{X: row.X + 16, Y: row.Y + rowH - 42, Width: row.Width - 32, Height: 34}
	}
	words := gfx.Rect{X: row.X + 16, Y: row.Y, Width: wordW, Height: rowH}
	if note == "" {
		pg.c.LabelOrEllipsis(title, words, gfx.TextStyle{Size: 13, Weight: 500, Color: pg.t.text})
	} else {
		ty := row.Y + 12
		if !inline {
			ty = row.Y + 10
		}
		pg.c.LabelOrEllipsis(title, gfx.Rect{X: words.X, Y: ty, Width: words.Width, Height: 20}, gfx.TextStyle{Size: 13, Weight: 500, Color: pg.t.text})
		pg.c.LabelOrEllipsis(note, gfx.Rect{X: words.X, Y: ty + 20, Width: words.Width, Height: 18}, gfx.TextStyle{Size: 12, Color: pg.t.muted})
	}
	if control != nil {
		control(cr)
	}
	pg.c.Fill(gfx.Rect{X: row.X + 12, Y: row.Y + rowH - 1, Width: row.Width - 24, Height: 1}, pg.t.cardLine)
	rel := row.Y + pg.scroll - pg.body.Y
	pg.rows[key] = rel
	pg.y += rowH
	pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)
	return rel
}

func (pg *pageCtx) reveal(key string, row gfx.Rect) {
	if key == "" || pg.p.revealKey != key {
		return
	}
	elapsed := time.Since(pg.p.revealAt)
	if elapsed > 700*time.Millisecond {
		return
	}
	shade := 1 - float32(elapsed)/(float32(700*time.Millisecond))
	pg.c.Rounded(row, 6, pg.t.accent.WithAlpha(.18*shade))
}

func (pg *pageCtx) text(r gfx.Rect, key, label, placeholder, initial string, readonly bool) {
	p := pg.p
	t := pg.t
	id := prefsID("field." + key)
	p.fieldByID[id] = key
	ed := p.editorFor(key, initial)
	bg := t.background
	border := t.border
	if c := pg.c; c.Focused() == id {
		border = t.accent
	}
	pg.c.Rounded(r, 5, bg)
	pg.c.RoundedBorder(r, 5, 1, border, bg)
	textRect := gfx.Rect{X: r.X + 9, Y: r.Y + (r.Height-20)/2, Width: max(10, r.Width-18), Height: 20}
	pg.c.HitWithOptions(id, r, label, gfx.HitOptions{
		Role: gfx.RoleTextField, Cursor: gfx.PointerCursorText, Value: ed.String(), ReadOnly: readonly,
		TextBounds: textRect, TextSize: 13, TextWeight: 400, TextColor: t.text,
	})
	if ed.RuneCount() == 0 {
		pg.c.LabelOrEllipsis(placeholder, gfx.Rect{X: textRect.X, Y: r.Y, Width: textRect.Width, Height: r.Height}, gfx.TextStyle{Size: 13, Color: t.muted})
	}
}

func (pg *pageCtx) switchControl(r gfx.Rect, idKey, label string, on bool) bool {
	t := pg.t
	id := prefsID("switch." + idKey)
	hit := gfx.Rect{X: r.X + r.Width - 46, Y: r.Y, Width: 46, Height: r.Height}
	pg.c.HitWithOptions(id, hit, label, gfx.HitOptions{Role: gfx.RoleSwitch, Checked: on})
	track := gfx.Rect{X: hit.X + 3, Y: hit.Y + (hit.Height-20)/2, Width: 40, Height: 20}
	knob := gfx.Rect{X: track.X + 4, Y: track.Y + 4, Width: 12, Height: 12}
	fill, ink := t.line, t.text
	if on {
		knob.X += 20
		fill, ink = t.accent, t.accentText
	}
	pg.c.Rounded(track, 10, fill)
	pg.c.Rounded(knob, 6, ink)
	return pg.c.Clicked(id)
}

func (pg *pageCtx) selectControl(r gfx.Rect, key, label, kind, value string, options []popupOption) {
	t := pg.t
	shown := value
	selected := 0
	for i, o := range options {
		if o.value == value {
			shown, selected = o.label, i
			break
		}
	}
	id := prefsID("select." + key)
	pg.c.HitWithOptions(id, r, label, gfx.HitOptions{Role: gfx.RoleCombobox, Value: shown, Expandable: true})
	pg.c.Rounded(r, 5, t.background)
	border := t.border
	if pg.p.popup != nil && pg.p.popup.kind == kind {
		border = t.accent
	}
	pg.c.RoundedBorder(r, 5, 1, border, t.background)
	arrow := gfx.Rect{X: r.X + r.Width - 26, Y: r.Y + (r.Height-16)/2, Width: 16, Height: 16}
	pg.c.DrawIcon(icons.ArrowDownSLine, arrow, t.muted)
	pg.c.LabelOrEllipsis(shown, gfx.Rect{X: r.X + 10, Y: r.Y, Width: max(10, r.Width-40), Height: r.Height}, gfx.TextStyle{Size: 13, Color: t.text})
	if pg.c.Clicked(id) {
		pg.p.popup = &prefsPopup{kind: kind, options: options, selected: selected, anchor: r}
		pg.w.scrollPopup()
		pg.c.RequestFrame()
	}
}

func (pg *pageCtx) stepper(r gfx.Rect, key, label string, value, lo, hi, step float32, display string, change func(float32)) {
	t := pg.t
	box := gfx.Rect{X: r.X + r.Width - min(r.Width, float32(180)), Y: r.Y, Width: min(r.Width, float32(180)), Height: r.Height}
	pg.c.Rounded(box, 5, t.background)
	pg.c.RoundedBorder(box, 5, 1, t.border, t.background)
	dec := gfx.Rect{X: box.X + 2, Y: box.Y + 2, Width: 28, Height: box.Height - 4}
	inc := gfx.Rect{X: box.X + box.Width - 30, Y: box.Y + 2, Width: 28, Height: box.Height - 4}
	decID, incID := prefsID("dec."+key), prefsID("inc."+key)
	if t.icon(pg.c, decID, dec.X, dec.Y, dec.Width, label+" -", icons.ArrowLeftSLine) {
		change(max(lo, roundStep(value-step, step)))
		pg.c.RequestFrame()
	}
	if t.icon(pg.c, incID, inc.X, inc.Y, inc.Width, label+" +", icons.ArrowRightSLine) {
		change(min(hi, roundStep(value+step, step)))
		pg.c.RequestFrame()
	}
	pg.c.HitWithOptions(prefsID("value."+key), gfx.Rect{X: dec.X + 28, Y: box.Y, Width: box.Width - 60, Height: box.Height}, display, gfx.HitOptions{Role: gfx.RoleSlider, Value: display, SkipFocus: true})
	pg.c.LabelCenter(display, gfx.Rect{X: dec.X + 28, Y: box.Y, Width: box.Width - 60, Height: box.Height}, gfx.TextStyle{Size: 13, Color: t.text})
}

func roundStep(v, step float32) float32 {
	if step >= 1 {
		return float32(math.Round(float64(v)))
	}
	places := float64(10)
	if step < .1 {
		places = 100
	}
	return float32(math.Round(float64(v)*places) / places)
}

func formatNumber(v float32) string {
	r := float64(math.Round(float64(v)*100)) / 100
	return strconv.FormatFloat(r, 'f', -1, 64)
}

func (pg *pageCtx) textField(key, title, note, label, placeholder, initial string) {
	pg.field(key, title, note, func(r gfx.Rect) {
		pg.text(r, key, label, placeholder, initial, false)
	})
}

func (pg *pageCtx) switchField(key, title, note string, on bool, set func(bool)) {
	pg.field(key, title, note, func(r gfx.Rect) {
		if pg.switchControl(r, key, title, on) {
			set(!on)
			pg.c.RequestFrame()
		}
	})
}

func (pg *pageCtx) selectField(key, title, note, kind, value string, options []popupOption) {
	pg.field(key, title, note, func(r gfx.Rect) {
		pg.selectControl(r, key, title, kind, value, options)
	})
}

func (pg *pageCtx) button(r gfx.Rect, idKey, title string, primary, disabled bool, click func()) {
	if overlayButton(pg.c, pg.t, prefsID("button."+idKey), r, title, primary, disabled) {
		click()
		pg.c.RequestFrame()
	}
}

// drawPopup paints the open select menu above the page, with a backdrop that
// dismisses it on an outside click.
func (w *Window) drawPopup(c *gfx.Canvas, size gfx.Size, t chrome) {
	p := w.prefs
	popup := p.popup
	if popup == nil {
		return
	}
	c.PushLayer(laySettingsPopup)
	defer c.PopLayer()
	screen := gfx.Rect{Width: size.Width, Height: size.Height}
	c.HitWithOptions(popupID("backdrop"), screen, "", gfx.HitOptions{SkipFocus: true, Backdrop: true})
	if c.Clicked(popupID("backdrop")) {
		p.popup = nil
		c.RequestFrame()
		return
	}
	const rowH float32 = 28
	const maxRows = 10
	width := max(float32(160), popup.anchor.Width)
	for _, o := range popup.options {
		width = max(width, min(float32(360), c.TextWidthWeight(o.label, 13, 400)+44))
	}
	width = min(width, max(float32(120), size.Width-16))
	rows := min(len(popup.options), maxRows)
	if rows == 0 {
		p.popup = nil
		return
	}
	height := float32(rows)*rowH + 8
	x := min(max(popup.anchor.X, float32(8)), max(float32(8), size.Width-width-8))
	y := popup.anchor.Y + popup.anchor.Height + 4
	if y+height > size.Height-8 {
		y = popup.anchor.Y - height - 4
	}
	y = max(y, float32(8))
	box := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	c.Rounded(box, 7, t.card)
	c.RoundedBorder(box, 7, 1, t.border, t.card)
	start := max(0, min(popup.scroll, max(0, len(popup.options)-rows)))
	c.Clip(box)
	for row := 0; row < rows && start+row < len(popup.options); row++ {
		i := start + row
		o := popup.options[i]
		r := gfx.Rect{X: box.X + 4, Y: box.Y + 4 + float32(row)*rowH, Width: box.Width - 8, Height: rowH}
		id := popupID("option." + strconv.Itoa(i))
		c.HitWithOptions(id, r, o.label, gfx.HitOptions{Role: gfx.RoleOption, Selected: i == popup.selected, SkipFocus: true})
		if i == popup.selected {
			c.Rounded(r, 5, t.hover)
		} else if c.Hovered() == id {
			c.Rounded(r, 5, t.surface)
		}
		c.LabelOrEllipsis(o.label, gfx.Rect{X: r.X + 8, Y: r.Y, Width: r.Width - 32, Height: r.Height}, gfx.TextStyle{Size: 13, Color: t.text})
		if o.note != "" {
			c.LabelOrEllipsis(o.note, gfx.Rect{X: r.X + r.Width - 22, Y: r.Y, Width: 16, Height: r.Height}, gfx.TextStyle{Size: 11, Color: t.muted})
		}
		if c.Clicked(id) {
			w.pickPopup(o.value)
			p.popup = nil
			c.RequestFrame()
			return
		}
	}
	c.Unclip()
	if len(popup.options) > rows {
		// A small chevron hints at more options; the wheel and arrow keys move
		// the selection through them.
		c.DrawIcon(icons.ArrowDownSLine, gfx.Rect{X: box.X + box.Width - 16, Y: box.Y + box.Height - 14, Width: 12, Height: 12}, t.muted)
	}
}

// drawMark paints a profile's tab mark: a glyph, a preset shell shape, or the
// plain terminal icon on a square of the profile's color. A profile with no
// color wears the quiet square (border face, text mark), so clearing the color
// never falls back to the shell's default color.
func drawMark(c *gfx.Canvas, r gfx.Rect, icon, color string, t chrome, command string) {
	mark := icon
	if mark == "" {
		mark = profile.IconFor(store.Profile{Command: command, Icon: icon})
	}
	if glyph := profile.Glyph(mark); glyph != "" {
		face, ink := t.border, t.text
		if color != "" {
			face = gfx.RGB24(palette.Mark(color, 0xcccccc))
			ink = readableOn(face, t.background, t.text)
		}
		c.Rounded(r, r.Width*.3, face)
		c.LabelCenter(glyph, r, gfx.TextStyle{Size: min(r.Height-2, r.Width*.72), Color: ink})
		return
	}
	if key := profile.IconKey(mark); key != "" {
		bg, fg, symbol := presetLook(key)
		c.Rounded(r, 3, gfx.RGB(bg[0], bg[1], bg[2]))
		c.LabelCenter(symbol, r, gfx.TextStyle{Size: min(r.Height-4, 12), Weight: 700, Color: gfx.RGB(fg[0], fg[1], fg[2])})
		return
	}
	face, ink := t.border, t.text
	if color != "" {
		face = gfx.RGB24(palette.Mark(color, 0xcccccc))
		ink = readableOn(face, t.background, t.text)
	}
	c.Rounded(r, r.Width*.3, face)
	size := r.Width * .62
	c.DrawIcon(icons.TerminalLine, gfx.Rect{X: r.X + (r.Width-size)/2, Y: r.Y + (r.Height-size)/2, Width: size, Height: size}, ink)
}

func presetLook(key string) (bg, fg [3]uint8, symbol string) {
	switch {
	case strings.HasPrefix(key, "pwsh7:"):
		if strings.HasSuffix(key, ":light") {
			return [3]uint8{0xe4, 0xe4, 0xe7}, [3]uint8{0x1d, 0x4e, 0xd8}, ">_"
		}
		if strings.HasSuffix(key, ":violet") {
			return [3]uint8{0x2e, 0x10, 0x65}, [3]uint8{0xc0, 0x84, 0xfc}, ">_"
		}
		return [3]uint8{0x1b, 0x22, 0x33}, [3]uint8{0x60, 0xa5, 0xfa}, ">_"
	case strings.HasPrefix(key, "powershell:"):
		switch {
		case strings.HasSuffix(key, ":ocean"):
			return [3]uint8{0x16, 0x4e, 0x63}, [3]uint8{0xa5, 0xf3, 0xfc}, ">_"
		case strings.HasSuffix(key, ":amber"):
			return [3]uint8{0x18, 0x18, 0x1b}, [3]uint8{0xf5, 0x9e, 0x0b}, ">_"
		}
		return [3]uint8{0x01, 0x24, 0x56}, [3]uint8{0x93, 0xc5, 0xfd}, ">_"
	case strings.HasPrefix(key, "cmd:"):
		switch {
		case strings.HasSuffix(key, ":matrix"):
			return [3]uint8{0x05, 0x0a, 0x06}, [3]uint8{0x22, 0xc5, 0x5e}, ">_"
		case strings.HasSuffix(key, ":amber"):
			return [3]uint8{0x14, 0x0d, 0x04}, [3]uint8{0xfc, 0xd3, 0x4d}, ">_"
		}
		return [3]uint8{0x0c, 0x0c, 0x0c}, [3]uint8{0xf4, 0xf4, 0xf5}, ">_"
	default: // bash
		switch {
		case strings.HasSuffix(key, ":ubuntu"):
			return [3]uint8{0x2c, 0x00, 0x1e}, [3]uint8{0xe9, 0x54, 0x20}, "$"
		case strings.HasSuffix(key, ":arch"):
			return [3]uint8{0x0f, 0x17, 0x2a}, [3]uint8{0x17, 0x93, 0xd1}, "$"
		}
		return [3]uint8{0x22, 0x27, 0x2b}, [3]uint8{0x4e, 0xaa, 0x25}, "$"
	}
}

// drawPreview paints a terminal card from the live draft: the scheme, the
// font, the cursor and the sixteen palette colors, so a change shows before
// it is saved.
func (pg *pageCtx) drawPreview() {
	w, t := pg.w, pg.t
	s := w.settings
	colors, ok := palette.ResolveNamed(s, s.ColorScheme)
	if !ok {
		colors = w.colors
	}
	bg := gfx.RGB24(colors.Background).Mix(t.background, float32(1-w.opacity(s.BackgroundOpacity)))
	fg := gfx.RGB24(colors.Foreground)
	cursorColor := gfx.RGB24(colors.Cursor)
	height := float32(118)
	box := gfx.Rect{X: pg.x, Y: pg.y, Width: pg.width, Height: height}
	pg.cards = append(pg.cards, box)
	pg.c.Rounded(box, 10, bg)
	pg.c.RoundedBorder(box, 10, 1, t.cardLine, bg)
	padX := min(max(s.Padding.X, 8), float32(28))
	padY := min(max(s.Padding.Y, 6), float32(18))
	face := gfx.MonoSystem
	if names := store.FontNames(s.Font.Family); len(names) > 0 {
		face = gfx.MonoStack(gfx.MonoFamily(names[0]), names[1:]...)
	}
	size := min(max(s.Font.Size, float32(9)), float32(18))
	lineH := min(max(s.Font.LineHeight, float32(.8)), float32(2.4))
	weight := float32(s.Font.Weight)
	line := []string{"$ " + locales.LineOne(), "  " + locales.LineTwo(), "  " + locales.LineThree()}
	y := box.Y + padY
	for i, textLine := range line {
		style := gfx.TextStyle{Mono: true, MonoFace: face, Size: size, Weight: weight, Color: fg}
		x := box.X + padX
		lineRect := gfx.Rect{X: x, Y: y, Width: box.Width - 2*padX - 18, Height: size * lineH}
		pg.c.Label(textLine, lineRect, style)
		if i == 0 {
			cur := gfx.Rect{X: x + pg.c.TextWidth(textLine, size) + 2, Y: y + 1, Width: 2, Height: size*lineH - 2}
			switch s.CursorShape {
			case "block":
				cur.Width = size * .6
			case "underline":
				cur.Width = size * .6
				cur.Y += cur.Height - 2
				cur.Height = 2
			}
			pg.c.Fill(cur, cursorColor)
		}
		y += size * lineH
	}
	// The sixteen colors in the two rows a terminal keeps them in.
	swatch := min(float32((box.Width-2*padX-7*4)/8), float32(18))
	if swatch > 3 {
		for row := 0; row < 2; row++ {
			for i := 0; i < 8; i++ {
				col := gfx.RGB24(colors.Palette[row*8+i])
				r := gfx.Rect{X: box.X + padX + float32(i)*(swatch+4), Y: box.Y + box.Height - padY/2 - float32(2-row)*(swatch+3) - swatch, Width: swatch, Height: swatch}
				pg.c.Rounded(r, 3, col)
				pg.c.RoundedBorder(r, 3, 1, t.cardLine, col)
			}
		}
	}
	pg.y += height + 10
	pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)
}

func popupOptions(pairs ...string) []popupOption {
	var out []popupOption
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, popupOption{value: pairs[i], label: pairs[i+1]})
	}
	return out
}
