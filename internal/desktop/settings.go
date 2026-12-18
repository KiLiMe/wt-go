package desktop

import (
	"errors"
	"fmt"
	"slices"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"wtgo/internal/palette"
	"wtgo/internal/profile"
	"wtgo/internal/store"
	"wtgo/internal/sys"
	"wtgo/internal/termview"
	"wtgo/locales"
)

type preferences struct {
	base     store.Settings
	draft    store.Settings
	schemes  []string
	selected int
}

func (w *Window) preferences() {
	w.dismiss()
	w.prefs = &preferences{base: w.settings, draft: w.settings.Clone(), schemes: palette.Names(w.settings)}
}

func language(tag string) {
	if tag == "" {
		if preferred := app.PreferredLanguages(); len(preferred) > 0 {
			tag = preferred[0]
		}
	}
	locales.SetLocale(tag)
}

func (w *Window) apply(s store.Settings) {
	w.settings = s
	w.profiles = profile.Resolve(s.Profiles, w.found)
	language(s.Language)
	colors := palette.Resolve(s)
	for _, tab := range w.tabs.Tabs {
		for _, view := range w.views.All(tab) {
			configureView(view, s, colors)
		}
	}
	if !w.explicit {
		w.defaultProfile = profile.Default(w.profiles, s.DefaultProfile, w.device)
	}
}

func (w *Window) save() error {
	draft := w.prefs.draft
	if err := draft.Validate(); err != nil {
		return err
	}
	// Preserve unknown fields and never overwrite edits made in another window.
	data, exists, err := sys.ReadSettings()
	if err != nil {
		return err
	}
	if exists {
		current, err := store.Parse(data)
		if err != nil {
			return err
		}
		if !store.Equal(current, w.prefs.base) {
			return errors.New("settings.json changed externally; reopen settings before saving")
		}
		draft.Extra = current.Extra
	}
	data, err = store.Marshal(draft)
	if err != nil {
		return err
	}
	if err = sys.WriteSettings(data); err != nil {
		return err
	}
	w.apply(draft)
	w.prefs = nil
	return nil
}

func cycle[T comparable](options []T, value T, delta int) T {
	if len(options) == 0 {
		return value
	}
	i := slices.Index(options, value)
	if i < 0 {
		return options[0]
	}
	return options[(i+len(options)+delta)%len(options)]
}

const settingCount = 8

func (w *Window) adjust(i, d int) {
	p := w.prefs
	s := &p.draft
	switch i {
	case 0:
		s.Language = cycle([]string{"", "en", "zh-Hans"}, s.Language, d)
	case 1:
		ids := []string{""}
		for _, profile := range w.profiles {
			if !profile.Hidden {
				ids = append(ids, profile.ID)
			}
		}
		s.DefaultProfile = cycle(ids, s.DefaultProfile, d)
	case 2:
		s.ColorScheme = cycle(p.schemes, s.ColorScheme, d)
	case 3:
		s.Font.Size = max(4, min(200, s.Font.Size+float32(d)))
	case 4:
		s.ScrollbackMB = max(0, min(1024, s.ScrollbackMB+d))
	case 5:
		s.PasteMultilineConfirm = !s.PasteMultilineConfirm
	case 6:
		s.ConfirmCloseWindow = !s.ConfirmCloseWindow
	case 7:
		s.ConfirmClose = cycle([]store.Confirm{store.ConfirmAlways, store.ConfirmNever, store.ConfirmRunning}, s.ConfirmClose, d)
	}
}

func (w *Window) preferencesKey(e gfx.KeyEvent) {
	p := w.prefs
	switch e.Key {
	case gfx.KeyEscape:
		w.prefs = nil
		w.err = nil
	case gfx.KeyDown, gfx.KeyTab:
		p.selected = (p.selected + 1) % settingCount
	case gfx.KeyUp:
		p.selected = (p.selected + settingCount - 1) % settingCount
	case gfx.KeyLeft:
		w.adjust(p.selected, -1)
	case gfx.KeyRight, gfx.KeySpace:
		w.adjust(p.selected, 1)
	case gfx.KeyEnter:
		w.err = w.save()
	}
}

func (w *Window) drawPreferences(c *gfx.Canvas, size gfx.Size) {
	p := w.prefs
	s := p.draft
	labels := [settingCount]string{locales.Language(), locales.DefaultProfile(), locales.ColorScheme(), locales.FontSize(), locales.Scrollback(), locales.PasteMultiline(), locales.ConfirmCloseWindow(), locales.ConfirmClose()}
	lang := s.Language
	if lang == "" {
		lang = locales.SystemLanguage()
	}
	toggle := func(v bool) string {
		if v {
			return "✓"
		}
		return "—"
	}
	values := [settingCount]string{lang, profile.Default(w.profiles, s.DefaultProfile, w.device).Name, s.ColorScheme, fmt.Sprint(s.Font.Size), fmt.Sprintf("%d MB", s.ScrollbackMB), toggle(s.PasteMultilineConfirm), toggle(s.ConfirmCloseWindow), map[store.Confirm]string{store.ConfirmNever: locales.Never(), store.ConfirmAlways: locales.Always(), store.ConfirmRunning: locales.Ask()}[s.ConfirmClose]}
	width := min(size.Width-20, float32(670))
	x := (size.Width - width) / 2
	y := float32(12)
	height := min(float32(464), size.Height-24)
	rows := max(1, min(settingCount, int((height-92)/46)))
	start := max(0, p.selected-rows+1)
	c.PushLayer(1)
	defer c.PopLayer()
	screen := gfx.Rect{Width: size.Width, Height: size.Height}
	c.Fill(screen, gfx.RGBA(0, 0, 0, .6))
	c.HitWithOptions(controlID(200), screen, locales.Settings(), gfx.HitOptions{SkipFocus: true})
	c.Rounded(gfx.Rect{X: x, Y: y, Width: width, Height: height}, 9, gfx.RGB24(0x262a33))
	c.Label(locales.Settings(), gfx.Rect{X: x + 18, Y: y, Width: width - 36, Height: 46}, gfx.TextStyle{Size: 17, Weight: 600, Color: gfx.RGB24(0xffffff)})
	for i := start; i < min(settingCount, start+rows); i++ {
		row := gfx.Rect{X: x + 8, Y: y + 46 + float32(i-start)*46, Width: width - 16, Height: 43}
		if i == p.selected {
			c.Rounded(row, 6, gfx.RGB24(0x363f51))
		}
		text := gfx.TextStyle{Size: 13, Color: gfx.RGB24(0xe6ebf1)}
		title := row
		title.X += 10
		title.Width = width*.45 - 18
		c.Clip(title)
		c.Label(labels[i], title, text)
		c.Unclip()
		value := row
		value.X = x + width*.45 + 34
		value.Width = width*.55 - 80
		c.Clip(value)
		c.LabelCenter(values[i], value, text)
		c.Unclip()
		for j, glyph := range []string{"‹", "›"} {
			b := gfx.Rect{X: x + width*.45, Y: row.Y + 4, Width: 32, Height: 34}
			if j == 1 {
				b.X = x + width - 44
			}
			if button(c, controlID(210+i*2+j), b, labels[i]+" "+glyph, glyph) {
				p.selected = i
				w.adjust(i, 2*j-1)
				c.RequestFrame()
			}
		}
	}
	for i, title := range []string{locales.Cancel(), locales.Save()} {
		r := gfx.Rect{X: x + width - 214 + float32(i)*102, Y: y + height - 42, Width: 94, Height: 33}
		if i == 1 {
			c.Rounded(r, 5, gfx.RGB24(0x326b9e))
		}
		if button(c, controlID(240+i), r, title, title) {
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

func configureView(view *termview.View, s store.Settings, colors palette.Colors) {
	view.Session.SetColors(colors)
	view.Session.SetScrollback(s.ScrollbackMB << 20)
	view.Session.SetCursor(s.CursorShape, s.CursorBlink)
	view.FontSize = s.Font.Size
	view.LineHeight = s.Font.LineHeight
	view.Weight = float32(s.Font.Weight)
	view.Face = gfx.MonoSystem
	if fonts := store.FontNames(s.Font.Family); len(fonts) > 0 {
		view.Face = gfx.MonoStack(gfx.MonoFamily(fonts[0]), fonts[1:]...)
	}
	view.Selection = colors.Selection
	view.Background = colors.Background
}
