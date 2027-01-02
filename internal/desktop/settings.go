package desktop

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/palette"
	"vivaterm/internal/pane"
	"vivaterm/internal/profile"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/internal/termview"
	"vivaterm/locales"
)

// preferences is the state of the settings page: the file's last copy, the
// live draft held on the window, and the page's own transient state (search,
// edited profile, recording action, scroll and text editors).
const (
	scrollProfiles = "profile-list"
	scrollSchemes  = "scheme-list"
)

type preferences struct {
	base     store.Settings
	baseData []byte

	page          string
	search        string
	schemeFilter  string
	keyFilter     string
	profileFilter string
	onlyChanged   bool
	numbered      bool
	recording     string
	editingID     string
	// editingShape is the preset a profile held before a character was typed
	// into its glyph box, so emptying the box keeps the shape, as the legacy
	// page did.
	editingShape   string
	revealKey      string
	revealAt       time.Time
	revealPending  bool
	note           string
	validation     string
	offset         map[string]float32
	contentH       map[string]float32
	bodyRect       gfx.Rect
	schemeRect     gfx.Rect
	profileRect    gfx.Rect
	schemeMax      float32
	profileMax     float32
	popup          *prefsPopup
	editors        map[string]*textEditor
	fieldByID      map[gfx.ID]string
	schemeNames    []string
	schemeSwatches map[string]schemeSwatch
}

type schemeSwatch struct {
	bg, fg gfx.Color
}

type prefsPopup struct {
	kind     string
	options  []popupOption
	selected int
	scroll   int
	anchor   gfx.Rect
}

type popupOption struct {
	value string
	label string
	note  string
}

// preferences shows the settings, which live in a regular tab: opening it
// again switches to that tab instead of replacing a draft in progress, and
// switching to another tab keeps the draft and the page it was on.
func (w *Window) preferences() {
	w.dismiss()
	w.closeExclusive()
	w.clearHeldKeys()
	if w.settingsTab != nil {
		for i, tab := range w.tabs.Tabs {
			if tab == w.settingsTab {
				w.activateTab(i)
				break
			}
		}
		w.restoreFileNote()
		w.syncTitle()
		w.inv.Invalidate()
		return
	}
	w.settingsTab = &pane.Tab{Name: locales.Settings()}
	w.insertTab(w.settingsTab)
	base := w.settings.Clone()
	p := &preferences{
		base:     base,
		baseData: w.settingsData,
		page:     pageGeneral,
		offset:   map[string]float32{},
		contentH: map[string]float32{},
		editors:  map[string]*textEditor{},
	}
	w.prefs = p
	w.restoreFileNote()
	w.syncTitle()
	w.inv.Invalidate()
}

// showingSettings reports whether the tab in front is the settings tab.
func (w *Window) showingSettings() bool {
	tab, ok := w.tabs.Front()
	return ok && tab == w.settingsTab && w.prefs != nil
}

func (w *Window) isSettingsTab(tab *pane.Tab) bool {
	return tab != nil && tab == w.settingsTab
}

// language applies the message catalog the settings name.
func language(tag string) {
	if tag == "" {
		if preferred := app.PreferredLanguages(); len(preferred) > 0 {
			tag = preferred[0]
		}
	}
	locales.SetLocale(tag)
}

// opacity clamps the window's opacity to the range the window can show. A
// zero or out-of-range value is opaque.
func (w *Window) opacity(v float64) float64 {
	switch {
	case v <= 0, v > 1:
		return 1
	case v < .3:
		return .3
	}
	return v
}

// effectiveOpacity is the opacity the window can actually show: the setting
// still has a value, but an unavailable desktop compositor (OnTransparentChange
// false) falls back to a fully opaque window instead of darkening it.
func (w *Window) effectiveOpacity() float64 {
	if !w.transparentActive {
		return 1
	}
	return w.opacity(w.settings.BackgroundOpacity)
}

// transparencyRequested reports whether settings ask for a see-through window.
func (w *Window) transparencyRequested() bool {
	return w.opacity(w.settings.BackgroundOpacity) < 1
}

// transparencyInactive reports that opacity is configured but the desktop could
// not composite the window, so the window is drawn opaque.
func (w *Window) transparencyInactive() bool {
	return w.transparencyRequested() && !w.transparentActive
}

// transparentChanged handles Viva's composition notification on the window
// thread: it records the real state, reapplies opacity to chrome and views,
// and repaints. The user's setting is left untouched.
func (w *Window) transparentChanged(active bool) {
	if w.transparentActive != active {
		w.transparentActive = active
		w.syncOpacity()
		w.inv.Invalidate()
	}
	w.transparencyStateLogged(active)
}

// transparencyStateLogged records the application-visible transparency state
// in vivaterm.log without repeating the same state. Viva has no diagnostic
// event for transparency, and the About/settings notice only covers an
// inactive fallback, so this application log is the only way to tell whether
// a window actually activated transparency.
func (w *Window) transparencyStateLogged(active bool) {
	opacity := w.opacity(w.settings.BackgroundOpacity)
	if opacity >= 1 {
		// Back to a normal opaque window: reset so enabling transparency again
		// logs the new state and the new opacity value.
		w.transparencyLogged, w.transparencyLoggedOn = false, false
		return
	}
	if w.transparencyLogged && w.transparencyLoggedOn == active {
		// Same continuous state (.5 -> .6, repeated callbacks): the first
		// entry's backgroundOpacity is kept in the log on purpose.
		return
	}
	w.transparencyLogged, w.transparencyLoggedOn = true, active
	if active {
		log.Printf("vivaterm: transparency active (backgroundOpacity=%.2f)", opacity)
		return
	}
	log.Printf("vivaterm: transparency inactive: compositor could not composite the window, drawing opaque (backgroundOpacity=%.2f)", opacity)
}

// syncOpacity applies the effective opacity to the window chrome and every
// terminal view without rewriting settings.
func (w *Window) syncOpacity() {
	o := w.effectiveOpacity()
	w.ui = resolveChrome(w.settings, w.colors).withOpacity(o)
	for _, tab := range w.tabs.Tabs {
		for _, v := range w.views.All(tab) {
			if v != nil {
				v.Opacity = float32(o)
			}
		}
	}
}

// fade applies the effective window opacity to a color painted directly on the
// canvas.
func (w *Window) fade(c gfx.Color) gfx.Color {
	o := w.effectiveOpacity()
	if o >= 1 {
		return c
	}
	c.Alpha *= float32(o)
	return c
}

// scrim fades a modal backdrop by the same effective opacity as the rest of
// the window.
func (w *Window) scrim(alpha float32) gfx.Color {
	return w.fade(gfx.RGBA(0, 0, 0, alpha))
}

// apply makes s the window's settings and gives every part of the window what
// it asks for. It is called for a save, a reload and every live preview.
func (w *Window) apply(s store.Settings) {
	w.settings = s
	w.profiles = profile.Resolve(s.Profiles, w.found)
	w.syncTabMarks()
	language(s.Language)
	w.syncMenuBarLanguage()
	w.colors = palette.Resolve(s)
	w.ui = resolveChrome(s, w.colors).withOpacity(w.effectiveOpacity())
	if w.ui.dark {
		app.SetNativeAppearance(app.AppearanceDark)
	} else {
		app.SetNativeAppearance(app.AppearanceLight)
	}
	if !w.explicit {
		w.defaultProfile = profile.Default(w.profiles, s.DefaultProfile, w.device)
	}
	for _, tab := range w.tabs.Tabs {
		for _, view := range w.views.All(tab) {
			w.syncView(view, s)
		}
	}
	if w.native != nil {
		_ = w.native.SetAlwaysOnTop(s.AlwaysOnTop)
	}
	w.syncTitle()
	// Viva only reports composition at window creation on some platforms, so
	// a live backgroundOpacity change has to record the new state itself.
	w.transparencyStateLogged(w.transparentActive)
	w.inv.Invalidate()
}

// syncTabMarks updates already-open tabs with the name, color and mark their
// profiles now hold. A profile no longer offered leaves its tab as it was.
func (w *Window) syncTabMarks() {
	for _, tab := range w.tabs.Tabs {
		if tab.ProfileID == "" {
			continue
		}
		for _, p := range w.profiles {
			if p.ID != tab.ProfileID {
				continue
			}
			tab.ProfileName, tab.Color, tab.Icon = p.Name, p.Color, p.Icon
			break
		}
	}
}

func (w *Window) syncView(view *termview.View, s store.Settings) {
	colors := w.colors
	view.Session.SetColors(colors)
	view.SetBaseFontSize(s.Font.Size)
	view.ScrollMultiplier = s.ScrollMultiplier
	view.LineHeight = s.Font.LineHeight
	view.Weight = float32(s.Font.Weight)
	if cat, ok := w.currentFontCatalog(); ok {
		choice := selectFontChoice(cat, s.Font.Family)
		view.Face = fontFace(choice)
		w.noteFontFault(s.Font.Family, choice)
	} else {
		view.Face = gfx.MonoSystem
		w.requestFonts()
	}
	view.Selection = colors.Selection
	view.Background = colors.Background
	view.Opacity = float32(w.effectiveOpacity())
	view.MinimumContrast = s.MinimumContrast
	view.CopyOnSelect = s.CopyOnSelect
	view.Links = linkSettings(s.Links)
	view.OnOpenLink = w.openLink
}

// parseSettings reads settings.json and keeps a theme that names a built-in or
// Ghostty scheme: store is pure and cannot see those catalogs, so the desktop
// restores the name once the palette has resolved it.
func parseSettings(data []byte) (store.Settings, error) {
	s, err := store.Parse(data)
	if err != nil {
		return s, err
	}
	var raw struct {
		Theme string `json:"theme"`
	}
	if json.Unmarshal(data, &raw) == nil && raw.Theme != "" {
		if _, ok := palette.ResolveNamed(s, raw.Theme); ok {
			s.Theme = raw.Theme
		}
	}
	return s, nil
}

// newView gives a freshly started terminal every setting that is fixed for
// the life of the terminal, as well as the live ones.
func (w *Window) newView(view *termview.View) {
	s := w.settings
	view.Session.SetScrollback(s.ScrollbackMB << 20)
	view.Session.SetCursor(s.CursorShape, s.CursorBlink)
	view.PaddingX, view.PaddingY = s.Padding.X, s.Padding.Y
	view.PaddingColor = s.PaddingColor
	view.PointerText = s.PointerText
	view.RightClick = s.RightClick
	view.RightClickPriority = s.RightClickCopyPastePriority
	w.syncView(view, s)
}

// settingsFileUnchanged reports whether settings.json still holds the bytes
// the window last loaded or saved, or the invalid content it started with or
// last rejected. A bad file that is still the exact bad content is not an
// external edit: saving over it is how the settings page repairs it.
func (w *Window) settingsFileUnchanged() (bool, error) {
	data, ok, err := sys.ReadSettings()
	if err != nil {
		return false, err
	}
	if !ok {
		return true, nil
	}
	if w.prefs != nil && w.prefs.baseData != nil && bytes.Equal(data, w.prefs.baseData) {
		return true, nil
	}
	if w.badData != nil && bytes.Equal(data, w.badData) {
		return true, nil
	}
	if w.prefs != nil && w.prefs.baseData != nil {
		// The file changed on disk to something else, valid or not: refuse
		// to write over another program's edit.
		return false, nil
	}
	if w.badData != nil {
		return false, nil
	}
	current, err := parseSettings(data)
	if err != nil {
		return false, nil
	}
	if w.prefs != nil {
		return store.Equal(current, w.prefs.base), nil
	}
	return store.Equal(current, w.settings), nil
}

// save writes the live draft to settings.json after validation, refusing to
// overwrite an external edit and preserving unknown fields.
func (w *Window) save() error {
	if w.prefs == nil {
		return errors.New("settings are not open")
	}
	w.syncEditors()
	// Arguments are one per field: trim and drop the empty ones on save, as
	// the legacy page did when it split its text box.
	for i := range w.settings.Profiles {
		args := w.settings.Profiles[i].Args[:0]
		for _, arg := range w.settings.Profiles[i].Args {
			if arg = strings.TrimSpace(arg); arg != "" {
				args = append(args, arg)
			}
		}
		w.settings.Profiles[i].Args = args
	}
	w.prefs.resetProfileEditors()
	draft := w.settings.Clone()
	draft.FillEmptyFont()
	if err := draft.Validate(); err != nil {
		w.prefs.validation = err.Error()
		w.prefs.note = ""
		return err
	}
	w.prefs.validation = ""
	unchanged, err := w.settingsFileUnchanged()
	if err != nil {
		w.prefs.note = locales.ErrSettings(err.Error())
		return err
	}
	if !unchanged {
		w.prefs.note = locales.SettingsChangedNote()
		return errors.New(w.prefs.note)
	}
	// Keep unknown keys from the file as it is now, including keys written
	// alongside our own since the page opened.
	data, ok, err := sys.ReadSettings()
	if err != nil {
		w.prefs.note = locales.ErrSettings(err.Error())
		return err
	}
	if ok {
		if current, err := parseSettings(data); err == nil {
			draft.Extra = current.Extra
		}
	}
	data, err = store.Marshal(draft)
	if err != nil {
		w.prefs.note = err.Error()
		return err
	}
	if err := sys.WriteSettings(data); err != nil {
		w.prefs.note = locales.ErrSettings(err.Error())
		return err
	}
	w.settingsData = data
	w.badData = nil
	w.clearSettingsError()
	w.prefs.base = draft.Clone()
	w.prefs.baseData = data
	w.clearSchemeCache()
	w.apply(draft)
	w.syncEditingShape()
	w.prefs.note = locales.Saved()
	return nil
}

// discard resets the draft to the file's last settings and stays on the page.
func (w *Window) discard() {
	p := w.prefs
	if p == nil {
		return
	}
	saved := p.base.Clone()
	// Pick up an external change the watcher held back while the draft was
	// dirty, as closing the page does.
	if data, ok, err := sys.ReadSettings(); err == nil && ok {
		if parsed, err := parseSettings(data); err == nil {
			saved, p.base, p.baseData = parsed, parsed.Clone(), data
			// Adopting an external file on Discard also moves the copy a
			// later settings tab starts from; otherwise reopening the page
			// compares against stale bytes and refuses every save.
			w.settingsData = data
			w.badData = nil
			w.clearSettingsError()
		}
	} else if err == nil && !ok {
		w.badData = nil
		w.clearSettingsError()
	}
	w.apply(saved)
	// The scheme list and swatches are derived from the draft the page held;
	// dropping the draft must drop them too or a deleted custom scheme stays
	// listed until the tab is opened again.
	w.clearSchemeCache()
	p.validation = ""
	p.note = ""
	w.restoreFileNote()
	p.resetEditors()
	if w.profileByID(p.editingID) == nil && (p.editingID != "" || p.page == pageProfiles) {
		w.selectFirstProfile()
	} else {
		w.syncEditingShape()
	}
	w.syncEditors()
}

// closeSettingsState drops the settings tab's state, rolling its draft back
// to what the file holds. The caller removes the tab from the strip.
func (w *Window) closeSettingsState() {
	if w.prefs != nil {
		w.discard()
	}
	w.prefs = nil
	w.settingsTab = nil
	w.lastSettingsFocus = gfx.ID{}
	w.focusRestore = gfx.ID{}
}

// closePreferences leaves the settings page, restoring the file's settings
// and re-reading a change the watcher held back.
func (w *Window) closePreferences() {
	if w.settingsTab != nil {
		if i := w.tabs.Index(w.settingsTab); i >= 0 {
			w.closeTab(i)
			return
		}
	}
	w.closeSettingsState()
	w.focus = 0
	w.inv.Invalidate()
}

func (w *Window) setNote(note string) {
	if w.prefs != nil {
		w.prefs.note = note
	}
	w.inv.Invalidate()
}

// prefsDirty reports whether the live draft differs from the file's copy.
func (w *Window) prefsDirty() bool {
	if w.prefs == nil {
		return false
	}
	w.syncEditors()
	return !store.Equal(w.settings, w.prefs.base)
}
