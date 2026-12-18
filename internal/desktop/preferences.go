package desktop

import (
	"fmt"
	"slices"

	"github.com/vivaui/viva/gfx"

	"wtgo/internal/palette"
	"wtgo/internal/profile"
	"wtgo/internal/store"
	"wtgo/locales"
)

type section struct {
	name string
	rows []int
}

func sections() []section {
	return []section{
		{locales.General(), []int{prefLanguage, prefDefault, prefWindowConfirm, prefClose}},
		{locales.Appearance(), []int{prefScheme, prefFont, prefWidth}},
		{locales.Interaction(), []int{prefScrollback, prefPaste}},
	}
}

func (w *Window) drawPreferences(c *gfx.Canvas, size gfx.Size) {
	p := w.prefs
	s := p.draft
	t := w.chrome()
	accent := t.background.Mix(t.text, .9)
	groups := sections()
	index := slices.IndexFunc(groups, func(g section) bool { return slices.Contains(g.rows, p.selected) })
	c.PushLayer(1)
	defer c.PopLayer()
	screen := gfx.Rect{Y: stripHeight, Width: size.Width, Height: size.Height - stripHeight}
	c.Fill(screen, t.background)
	c.HitWithOptions(controlID(200), screen, locales.Settings(), gfx.HitOptions{SkipFocus: true})
	narrow := size.Width < 680 || size.Height < 240
	side := min(220, size.Width*.25)
	top := float32(stripHeight + 20)
	gap := float32(24)
	footer := float32(60)
	if narrow {
		side = 0
		gap = 10
		top = stripHeight + 48
	}
	if size.Height < 320 {
		footer = 44
		top -= 12
	}
	if side > 0 {
		c.Fill(gfx.Rect{Y: stripHeight, Width: side, Height: screen.Height - footer}, t.surface)
	}
	for i, g := range groups {
		id := controlID(400 + i)
		r := gfx.Rect{X: 10, Y: top + float32(i)*42, Width: side - 20, Height: 38}
		if narrow {
			r = gfx.Rect{X: float32(i)*size.Width/3 + 4, Y: stripHeight + 3, Width: size.Width/3 - 8, Height: 32}
		}
		c.HitWithOptions(id, r, g.name, gfx.HitOptions{Role: gfx.RoleTab, SkipFocus: true})
		style := gfx.TextStyle{Size: 14, Color: t.text}
		if index == i || c.Hovered() == id {
			c.Rounded(r, 6, t.hover)
		}
		if index == i {
			style.Weight = 600
			c.Rounded(gfx.Rect{X: r.X, Y: r.Y + 8, Width: 3, Height: r.Height - 16}, 1.5, accent)
		}
		if narrow {
			if c.TextWidthWeight(g.name, style.Size, style.Weight) > r.Width-6 {
				style.Size = 11
			}
			c.LabelCenter(g.name, r, style)
		} else {
			r.X += 16
			c.Label(g.name, r, style)
		}
		if c.Clicked(id) {
			p.selected = g.rows[0]
			c.RequestFrame()
		}
	}
	x := side + gap
	width := min(880, size.Width-x-gap)
	if !narrow && size.Height >= 380 {
		c.Label(groups[index].name, gfx.Rect{X: x, Y: top, Width: width, Height: 38}, gfx.TextStyle{Size: 24, Weight: 650, Color: t.text})
		top += 56
	}
	fields := w.fields()
	rows := groups[index].rows
	available := size.Height - footer - top - 6
	count := min(len(rows), max(1, int(available/44)))
	start := max(0, slices.Index(rows, p.selected)-count+1)
	height := min(82, available/float32(count))
	for j, i := range rows[start : start+count] {
		r := gfx.Rect{X: x, Y: top + float32(j)*height, Width: width, Height: height - 4}
		w.preferenceRow(c, t, r, i, fields[i])
	}
	if index == 1 && available-height*float32(count) > 88 {
		colors := palette.Resolve(s)
		r := gfx.Rect{X: x, Y: top + height*float32(count) + 10, Width: width, Height: 68}
		c.Rounded(r, 6, gfx.RGB24(colors.Background))
		for i, v := range colors.Palette {
			c.Rounded(gfx.Rect{X: x + 14 + float32(i)*(width-28)/16, Y: r.Y + 18, Width: (width-28)/16 - 3, Height: 32}, 3, gfx.RGB24(v))
		}
	}
	c.Fill(gfx.Rect{Y: size.Height - footer, Width: size.Width, Height: footer}, t.surface)
	for i, title := range []string{locales.Cancel(), locales.Save()} {
		id := controlID(240 + i)
		r := gfx.Rect{X: size.Width - gap - 200 + float32(i)*104, Y: size.Height - footer/2 - 16, Width: 96, Height: 32}
		c.HitWithOptions(id, r, title, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
		fill, ink := t.hover, t.text
		if i == 1 {
			fill, ink = accent, t.background
		}
		if c.Hovered() == id {
			fill = fill.Mix(ink, .14)
		}
		c.Rounded(r, 5, fill)
		c.LabelCenter(title, r, gfx.TextStyle{Size: 14, Weight: 500, Color: ink})
		if c.Clicked(id) {
			if i == 1 {
				w.err = w.save()
			} else {
				w.prefs = nil
				w.err = nil
			}
			c.RequestFrame()
			return
		}
	}
}

type preferenceField struct{ label, note, value string }

func (w *Window) fields() [settingCount]preferenceField {
	s := w.prefs.draft
	lang := map[string]string{"": locales.SystemLanguage(), "en": "English", "zh-Hans": "简体中文"}[s.Language]
	if lang == "" {
		lang = s.Language
	}
	closePolicy := map[store.Confirm]string{store.ConfirmNever: locales.Never(), store.ConfirmAlways: locales.Always(), store.ConfirmRunning: locales.Ask()}
	width := map[string]string{"compact": locales.AsWideAsName(), "equal": locales.AllTheSame()}
	return [settingCount]preferenceField{
		prefLanguage:      {locales.Language(), locales.LanguageNote(), lang},
		prefDefault:       {locales.DefaultProfile(), locales.DefaultProfileNote(), profile.Default(w.profiles, s.DefaultProfile, w.device).Name},
		prefWindowConfirm: {locales.ConfirmCloseWindow(), locales.ConfirmCloseWindowNote(), ""},
		prefClose:         {locales.ConfirmClose(), locales.ConfirmCloseNote(), closePolicy[s.ConfirmClose]},
		prefScheme:        {locales.ColorScheme(), locales.ColorSchemeNote(), s.ColorScheme},
		prefFont:          {locales.FontSize(), locales.FontSizeNote(), fmt.Sprint(s.Font.Size)},
		prefWidth:         {locales.TabWidth(), locales.TabWidthNote(), width[s.TabWidth]},
		prefScrollback:    {locales.Scrollback(), locales.ScrollbackNote(), fmt.Sprintf("%d MB", s.ScrollbackMB)},
		prefPaste:         {locales.PasteMultiline(), locales.PasteMultilineNote(), ""},
	}
}

func (w *Window) preferenceRow(c *gfx.Canvas, t chrome, r gfx.Rect, i int, f preferenceField) {
	p := w.prefs
	s := p.draft
	x, width := r.X, r.Width
	accent := t.background.Mix(t.text, .9)
	bg := t.background.Mix(t.text, .085)
	if i == p.selected {
		bg = t.surface
	}
	c.Rounded(r, 6, bg)
	box := gfx.Rect{X: x + width - min(222, width*.46) - 10, Y: r.Y + (r.Height-32)/2, Width: min(222, width*.46), Height: 32}
	title := gfx.Rect{X: x + 14, Y: r.Y, Width: box.X - x - 24, Height: r.Height}
	toggle := i == prefPaste || i == prefWindowConfirm
	if toggle {
		title.Width = width - 90
	}
	if r.Height >= 60 && title.Width >= 200 {
		title.Height = 24
		title.Y += r.Height/2 - 22
		note := title
		note.Y += 23
		c.LabelOrEllipsis(f.note, note, gfx.TextStyle{Size: 12, Color: t.muted})
	}
	c.LabelOrEllipsis(f.label, title, gfx.TextStyle{Size: 14, Weight: 500, Color: t.text})
	if toggle {
		on := s.PasteMultilineConfirm
		if i == prefWindowConfirm {
			on = s.ConfirmCloseWindow
		}
		id := controlID(210 + i*2)
		c.HitWithOptions(id, r, f.label, gfx.HitOptions{Role: gfx.RoleSwitch, SkipFocus: true})
		track := gfx.Rect{X: x + width - 56, Y: box.Y + 6, Width: 40, Height: 20}
		knob := gfx.Rect{X: track.X + 4, Y: track.Y + 4, Width: 12, Height: 12}
		fill, ink := t.line, t.text
		if on {
			knob.X += 20
			fill, ink = accent, t.background
		}
		c.Rounded(track, 10, fill)
		c.Rounded(knob, 6, ink)
		if c.Clicked(id) {
			p.selected = i
			w.adjust(i, 1)
			c.RequestFrame()
		}
		return
	}
	c.Rounded(box, 5, t.background)
	text := box
	text.X += 30
	text.Width -= 60
	c.Clip(text)
	c.LabelCenter(f.value, text, gfx.TextStyle{Size: 13, Color: t.text})
	c.Unclip()
	for k, glyph := range []string{"‹", "›"} {
		if t.icon(c, controlID(210+i*2+k), box.X+float32(k)*(box.Width-30), box.Y+3, 30, f.label+" "+glyph, glyphs[glyph]) {
			p.selected = i
			w.adjust(i, 2*k-1)
			c.RequestFrame()
		}
	}
}
