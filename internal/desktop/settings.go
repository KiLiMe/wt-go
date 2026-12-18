package desktop

import (
	"errors"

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
	w.colors = palette.Resolve(s)
	for _, tab := range w.tabs.Tabs {
		for _, view := range w.views.All(tab) {
			configureView(view, s, w.colors)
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

const (
	prefLanguage = iota
	prefDefault
	prefWindowConfirm
	prefClose
	prefScheme
	prefFont
	prefWidth
	prefScrollback
	prefPaste
	settingCount
)

func (w *Window) adjust(i, d int) {
	p := w.prefs
	s := &p.draft
	switch i {
	case prefLanguage:
		s.Language = cycle([]string{"", "en", "zh-Hans"}, s.Language, d)
	case prefDefault:
		ids := []string{""}
		for _, profile := range w.profiles {
			if !profile.Hidden {
				ids = append(ids, profile.ID)
			}
		}
		s.DefaultProfile = cycle(ids, s.DefaultProfile, d)
	case prefScheme:
		s.ColorScheme = cycle(p.schemes, s.ColorScheme, d)
	case prefFont:
		s.Font.Size = max(4, min(200, s.Font.Size+float32(d)))
	case prefScrollback:
		s.ScrollbackMB = max(0, min(1024, s.ScrollbackMB+d))
	case prefPaste:
		s.PasteMultilineConfirm = !s.PasteMultilineConfirm
	case prefWindowConfirm:
		s.ConfirmCloseWindow = !s.ConfirmCloseWindow
	case prefWidth:
		s.TabWidth = cycle([]string{"equal", "compact"}, s.TabWidth, d)
	case prefClose:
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
