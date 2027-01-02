package desktop

import (
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/locales"
)

const (
	pageGeneral     = "general"
	pageInteraction = "interaction"
	pageAppearance  = "appearance"
	pageProfiles    = "profiles"
	pageActions     = "actions"
	pageAdvanced    = "advanced"
)

// Layer bands: the settings page paints its cards below its content so that a
// card background can be painted after the rows it holds are laid out, and
// overlays sit above everything.
const (
	laySettingsBack  = 1
	laySettingsCard  = 2
	laySettings      = 3
	laySettingsPopup = 4
	layOverlay       = 5
	layOverlayCard   = 6
	layError         = 7
)

type pageDef struct {
	id    string
	label func() string
	note  func() string
}

func pages() []pageDef {
	return []pageDef{
		{pageGeneral, locales.General, locales.GeneralNote},
		{pageInteraction, locales.Interaction, locales.InteractionNote},
		{pageAppearance, locales.Appearance, locales.AppearanceNote},
		{pageProfiles, locales.Profiles, locales.DefaultsNote},
		{pageActions, locales.Actions, locales.ActionsNote},
		{pageAdvanced, locales.Advanced, locales.AdvancedNote},
	}
}

func pageTitle(page string) string {
	for _, p := range pages() {
		if p.id == page {
			return p.label()
		}
	}
	return locales.Profiles()
}

func pageNote(page string) string {
	for _, p := range pages() {
		if p.id == page {
			return p.note()
		}
	}
	return locales.DefaultsNote()
}

func (w *Window) selectPage(page string) {
	p := w.prefs
	if p == nil {
		return
	}
	p.page = page
	p.search = ""
	p.recording = ""
	if page == pageProfiles {
		if p.editingID == "" {
			w.selectFirstProfile()
		}
	}
	w.resetEditor("search")
	w.inv.Invalidate()
}

// preferencesText resolves the native editor for the text field that has focus.
func (w *Window) preferencesText(ctx app.TextInputContext) *app.TextInput {
	p := w.prefs
	if p == nil {
		return nil
	}
	key, ok := p.fieldByID[ctx.ID]
	if !ok {
		return nil
	}
	ed := p.editorFor(key, "")
	if ed == nil {
		return nil
	}
	return &app.TextInput{
		State: app.TextStateOf(ed),
		OnEvent: func(e app.TextEvent) (app.TextState, error) {
			e.Apply(ed)
			if w.syncEditors() {
				w.apply(w.settings)
			} else {
				w.inv.Invalidate()
			}
			return app.TextStateOf(ed), nil
		},
	}
}

func (w *Window) preferencesKey(e gfx.KeyEvent) gfx.EventResult {
	p := w.prefs
	if p == nil {
		return gfx.EventResult{}
	}
	if e.Release {
		return gfx.EventResult{}
	}
	if p.popup != nil {
		w.recordModalKeyEvent(e)
		switch e.Key {
		case gfx.KeyEscape:
			if !e.Repeat {
				p.popup = nil
				w.focus = 0
			}
		case gfx.KeyUp:
			// Direction repeats keep moving through the options.
			if p.popup.selected > 0 {
				p.popup.selected--
			}
			w.scrollPopup()
		case gfx.KeyDown:
			if p.popup.selected < len(p.popup.options)-1 {
				p.popup.selected++
			}
			w.scrollPopup()
		case gfx.KeyEnter:
			if !e.Repeat {
				w.pickPopup(p.popup.options[min(p.popup.selected, len(p.popup.options)-1)].value)
				p.popup = nil
				w.focus = 0
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if p.recording != "" {
		w.recordModalKeyEvent(e)
		if e.Repeat {
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		switch e.Key {
		case gfx.KeyEscape:
			p.recording = ""
		default:
			if key, ok := chord(e); ok {
				w.setKeybinding(p.recording, key)
				p.recording = ""
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if e.Key == gfx.KeyEscape {
		w.recordModalKeyEvent(e)
		if !e.Repeat {
			w.closePreferences()
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	// While a text field is focused only Escape and Enter arrive here; other
	// keys were consumed by the native editor. Keep Enter from doing anything
	// else on the page.
	if e.Key == gfx.KeyEnter {
		w.recordModalKeyEvent(e)
		return gfx.EventResult{Handled: true}
	}
	// Global shortcuts stay live on the settings tab, including while a text
	// field has the keyboard, so the palette and tab actions do not go dead
	// just because the person is editing a setting. Ctrl+Tab and
	// Ctrl+Shift+Tab are bindings here, not focus traversal.
	if keyboard, ok := chord(e); ok {
		for _, kb := range w.settings.Keybindings {
			if sameChord(kb.Key, keyboard) && w.dispatch(kb.Action, e.Repeat) {
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
	}
	// Plain Tab and Shift+Tab are Viva's focus traversal; returning them
	// unhandled lets the canvas move focus between the page's controls.
	if e.Key == gfx.KeyTab && e.Modifiers&(gfx.ModifierControl|gfx.ModifierAlt|gfx.ModifierMeta) == 0 {
		// Plain focus traversal still belongs to the settings modal: a held
		// Tab must not reach the terminal once settings closes.
		w.recordModalKeyEvent(e)
		return gfx.EventResult{}
	}
	w.recordModalKeyEvent(e)
	return gfx.EventResult{Handled: true}
}

func (w *Window) preferencesScroll(e gfx.ScrollEvent) gfx.EventResult {
	p := w.prefs
	if p == nil || e.DeltaY == 0 {
		return gfx.EventResult{Handled: true}
	}
	if p.popup != nil {
		if e.DeltaY < 0 && p.popup.selected > 0 {
			p.popup.selected--
		} else if e.DeltaY > 0 && p.popup.selected < len(p.popup.options)-1 {
			p.popup.selected++
		}
		w.scrollPopup()
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	delta := e.DeltaY
	if p.contains(p.schemeRect, e.X, e.Y) {
		p.offset[scrollSchemes] = clampScroll(p.offset[scrollSchemes]+delta, p.schemeMax)
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if p.contains(p.profileRect, e.X, e.Y) {
		p.offset[scrollProfiles] = clampScroll(p.offset[scrollProfiles]+delta, p.profileMax)
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if p.contains(p.bodyRect, e.X, e.Y) {
		maxScroll := max(0, p.contentH[p.page]-p.bodyRect.Height)
		p.offset[p.page] = clampScroll(p.offset[p.page]+delta, maxScroll)
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{Handled: true}
}

func clampScroll(v, maxScroll float32) float32 {
	if maxScroll < 0 {
		maxScroll = 0
	}
	return max(0, min(v, maxScroll))
}

func (p *preferences) contains(r gfx.Rect, x, y float32) bool {
	return r.Width > 0 && r.Height > 0 && x >= r.X && y >= r.Y && x < r.X+r.Width && y < r.Y+r.Height
}

func (w *Window) drawPreferences(c *gfx.Canvas, size gfx.Size) {
	p := w.prefs
	if p == nil {
		return
	}
	if w.syncEditors() {
		w.apply(w.settings)
	}
	t := w.chrome()
	accent := t.accent
	screen := gfx.Rect{Y: stripHeight, Width: size.Width, Height: max(0, size.Height-stripHeight)}
	c.PushLayer(laySettingsBack)
	c.Fill(screen, t.background)
	c.PopLayer()
	c.PushLayer(laySettings)
	c.HitWithOptions(prefsID("page"), screen, locales.Settings(), gfx.HitOptions{SkipFocus: true})
	p.fieldByID = map[gfx.ID]string{}
	narrow := size.Width < 680 || size.Height < 280
	side := min(float32(220), size.Width*.28)
	top := float32(stripHeight + 14)
	footer := float32(50)
	if size.Height < 340 {
		footer = 42
		top = stripHeight + 6
	}
	gap := float32(20)
	navH := float32(0)
	if narrow {
		side = 0
		gap = 8
		navH = 66
		if strings.TrimSpace(p.search) != "" {
			// The hit list takes the place of the page tabs while searching,
			// so a narrow window can still see and click what it found. Leave
			// room for the footer and a readable strip of body below it.
			want := min(max(float32(150), size.Height*.35), 240)
			limit := max(float32(66), size.Height-footer-stripHeight-50)
			navH = min(want, limit)
		}
		top = stripHeight + navH + 4
	}
	// The footer first, because it sits above the page body and is always
	// reachable however small the window is.
	footerRect := gfx.Rect{Y: size.Height - footer, Width: size.Width, Height: footer}
	c.Fill(footerRect, t.surface)
	c.Fill(gfx.Rect{X: 0, Y: footerRect.Y, Width: size.Width, Height: 1}, t.line)
	w.drawPrefsFooter(c, footerRect, t)
	if w.prefs == nil {
		c.PopLayer()
		return
	}
	// Left navigation.
	if !narrow {
		nav := gfx.Rect{Y: stripHeight, Width: side, Height: size.Height - stripHeight - footer}
		c.Fill(nav, t.surface)
		c.Fill(gfx.Rect{X: side - 1, Y: stripHeight, Width: 1, Height: nav.Height}, t.line)
		navTop := top
		searchRect := gfx.Rect{X: 12, Y: navTop, Width: side - 24, Height: 32}
		navTop = w.drawSearchBox(c, t, searchRect) + 8
		w.drawNav(c, t, p, gfx.Rect{X: 8, Y: navTop, Width: side - 16, Height: size.Height - footer - navTop - 8}, accent)
		top = stripHeight + 18
	} else {
		w.drawCompactNav(c, t, p, gfx.Rect{X: 0, Y: stripHeight, Width: size.Width, Height: navH}, accent)
	}
	// The body.
	x := side + gap
	width := min(float32(880), size.Width-x-gap)
	if narrow {
		x = 10
		width = max(200, size.Width-20)
	}
	headerH := float32(0)
	if !narrow && size.Height >= 380 {
		title, note := pageTitle(p.page), pageNote(p.page)
		if p.page == pageProfiles {
			if pr := w.currentProfile(); pr != nil {
				title = pr.Name
			}
		}
		c.LabelOrEllipsis(title, gfx.Rect{X: x, Y: top, Width: width, Height: 34}, gfx.TextStyle{Size: 22, Weight: 650, Color: t.text})
		c.LabelOrEllipsis(note, gfx.Rect{X: x, Y: top + 32, Width: width, Height: 18}, gfx.TextStyle{Size: 12, Color: t.muted})
		headerH = 56
		top += headerH
	}
	if p.validation != "" {
		// A validation error stays above the page, red and readable, while the
		// draft itself stays untouched for the person to correct.
		ban := gfx.Rect{X: x, Y: top, Width: width, Height: 34}
		c.Rounded(ban, 6, withAlpha(t.danger, .14))
		c.RoundedBorder(ban, 6, 1, withAlpha(t.danger, .5), withAlpha(t.danger, .14))
		c.LabelOrEllipsis(p.validation, gfx.Rect{X: ban.X + 10, Y: ban.Y, Width: ban.Width - 20, Height: ban.Height}, gfx.TextStyle{Size: 12, Color: t.danger})
		top += 40
	}
	body := gfx.Rect{X: x, Y: top, Width: width, Height: max(20, size.Height-footer-top-4)}
	p.bodyRect = body
	scroll := p.offset[p.page]
	ctx := &pageCtx{
		w: w, c: c, t: t, p: p, x: x, y: body.Y - scroll, width: width,
		scroll: scroll, body: body,
	}
	c.Clip(body)
	ctx.drawPage()
	c.Unclip()
	p.contentH[p.page] = ctx.maxY + 16
	if p.revealKey != "" && p.revealPending {
		if y, ok := ctx.rows[p.revealKey]; ok {
			// rows holds the row's offset in the page content, not a window
			// coordinate: subtract only the margin, never body.Y again.
			maxScroll := max(0, p.contentH[p.page]-body.Height)
			p.offset[p.page] = clampScroll(y-70, maxScroll)
		}
		p.revealPending = false
		// Start the fade when the row first becomes visible: building a page
		// (font enumeration) may take longer than the fade itself.
		p.revealAt = time.Now()
		c.RequestFrame()
	}
	// Paint card backgrounds under the content layer, clipped to the body.
	if len(ctx.cards) > 0 {
		c.PushLayer(laySettingsCard)
		c.Clip(body)
		for _, card := range ctx.cards {
			c.Rounded(card, 10, t.card)
			c.RoundedBorder(card, 10, 1, t.cardLine, t.card)
		}
		c.Unclip()
		c.PopLayer()
	}
	c.PopLayer() // laySettings
	if p.popup != nil {
		w.drawPopup(c, size, t)
	}
	if p.revealKey != "" {
		if time.Since(p.revealAt) > 700*time.Millisecond {
			p.revealKey = ""
		} else {
			c.RequestFrame()
		}
	}
}

func (w *Window) drawPrefsFooter(c *gfx.Canvas, r gfx.Rect, t chrome) {
	p := w.prefs
	y := r.Y + (r.Height-32)/2
	compact := r.Width < 620
	labelLeft := float32(14)
	if !compact {
		if overlayButton(c, t, prefsID("open-settings-file"), gfx.Rect{X: 14, Y: y, Width: 150, Height: 32}, locales.OpenSettingsFile(), false, false) {
			w.openSettingsFile()
		}
		labelLeft = 174
	}
	btnW := float32(92)
	if compact {
		btnW = 72
	}
	right := r.X + r.Width - 12
	save := gfx.Rect{X: right - btnW, Y: y, Width: btnW, Height: 32}
	right = save.X - 6
	discard := gfx.Rect{X: right - btnW, Y: y, Width: btnW, Height: 32}
	right = discard.X - 6
	cancel := gfx.Rect{X: right - btnW, Y: y, Width: btnW, Height: 32}
	note := p.note
	if note == "" && p.validation != "" {
		note = locales.SaveRefusedNote()
	}
	if note == "" && w.prefsDirty() {
		note = locales.UnsavedChanges()
	}
	if note != "" && cancel.X-labelLeft > 60 {
		color := t.muted
		if p.validation != "" && p.note == "" {
			color = t.danger
		}
		c.LabelOrEllipsis(note, gfx.Rect{X: labelLeft, Y: r.Y, Width: max(40, cancel.X-labelLeft-10), Height: r.Height}, gfx.TextStyle{Size: 11, Color: color})
	}
	if overlayButton(c, t, prefsID("cancel"), cancel, locales.Cancel(), false, false) {
		w.closePreferences()
		c.RequestFrame()
		return
	}
	if overlayButton(c, t, prefsID("discard"), discard, locales.Discard(), false, !w.prefsDirty()) {
		w.discard()
		c.RequestFrame()
		return
	}
	if overlayButton(c, t, prefsID("save"), save, locales.Save(), true, false) {
		if err := w.save(); err != nil {
			// The note or banner says why; stay on the page.
		}
		c.RequestFrame()
	}
}

func (w *Window) drawSearchBox(c *gfx.Canvas, t chrome, r gfx.Rect) float32 {
	p := w.prefs
	id := prefsID("search")
	p.fieldByID[id] = "search"
	ed := p.editorFor("search", p.search)
	c.Rounded(r, 5, t.background)
	focus := c.Focused() == id
	border := t.border
	if focus {
		border = t.accent
	}
	c.RoundedBorder(r, 5, 1, border, t.background)
	textRect := gfx.Rect{X: r.X + 9, Y: r.Y + 6, Width: r.Width - 18, Height: 20}
	c.HitWithOptions(id, r, locales.SearchSettings(), gfx.HitOptions{
		Role: gfx.RoleTextField, Cursor: gfx.PointerCursorText, Value: ed.String(),
		TextBounds: textRect, TextSize: 13, TextWeight: 400, TextColor: t.text,
	})
	if ed.RuneCount() == 0 {
		c.LabelOrEllipsis(locales.SearchSettings(), gfx.Rect{X: textRect.X, Y: r.Y, Width: textRect.Width, Height: r.Height}, gfx.TextStyle{Size: 13, Color: t.muted})
	}
	return r.Y + r.Height
}

func (w *Window) drawNav(c *gfx.Canvas, t chrome, p *preferences, r gfx.Rect, accent gfx.Color) {
	c.Clip(r)
	defer c.Unclip()
	words := strings.ToLower(strings.TrimSpace(p.search))
	if words != "" {
		w.drawSearchHits(c, t, p, r, 42)
		return
	}
	for i, pg := range pages() {
		row := gfx.Rect{X: r.X, Y: r.Y + float32(i)*36, Width: r.Width, Height: 32}
		id := navID("page." + pg.id)
		active := p.page == pg.id
		c.HitWithOptions(id, row, pg.label(), gfx.HitOptions{Role: gfx.RoleTab, Selected: active})
		if active {
			c.Rounded(row, 6, t.hover)
			c.Rounded(gfx.Rect{X: row.X, Y: row.Y + 8, Width: 3, Height: row.Height - 16}, 1.5, accent)
		} else if c.Hovered() == id {
			c.Rounded(row, 6, t.surface)
		}
		style := gfx.TextStyle{Size: 13, Color: t.text}
		if active {
			style.Weight = 600
		}
		c.Label(pg.label(), gfx.Rect{X: row.X + 14, Y: row.Y, Width: row.Width - 18, Height: row.Height}, style)
		if c.Clicked(id) {
			w.selectPage(pg.id)
			c.RequestFrame()
			return
		}
	}
}

// drawSearchHits paints the settings that answer the search, each clickable
// to reveal its row on the page that holds it. Both the wide navigation column
// and the narrow compact bar use it.
func (w *Window) drawSearchHits(c *gfx.Canvas, t chrome, p *preferences, r gfx.Rect, rowH float32) {
	words := strings.ToLower(strings.TrimSpace(p.search))
	if words == "" || r.Width <= 0 || r.Height <= 0 {
		return
	}
	hits := searchSettingsIndex(words)
	if len(hits) == 0 {
		c.LabelOrEllipsis(locales.NoMatchingSettings(), gfx.Rect{X: r.X + 6, Y: r.Y + 4, Width: max(20, r.Width-12), Height: 40}, gfx.TextStyle{Size: 12, Color: t.muted})
		return
	}
	c.Clip(r)
	defer c.Unclip()
	for i, h := range hits {
		row := gfx.Rect{X: r.X, Y: r.Y + float32(i)*rowH, Width: r.Width, Height: rowH - 2}
		if row.Y+row.Height > r.Y+r.Height {
			break
		}
		id := navID("hit." + h.key + "." + h.page)
		c.HitWithOptions(id, row, h.name, gfx.HitOptions{Role: gfx.RoleButton})
		if c.Hovered() == id {
			c.Rounded(row, 6, t.hover)
		}
		nameH := row.Height - 16
		c.LabelOrEllipsis(h.name, gfx.Rect{X: row.X + 10, Y: row.Y + 1, Width: row.Width - 20, Height: nameH}, gfx.TextStyle{Size: 13, Color: t.text})
		c.LabelOrEllipsis(h.pageName, gfx.Rect{X: row.X + 10, Y: row.Y + row.Height - 17, Width: row.Width - 20, Height: 16}, gfx.TextStyle{Size: 11, Color: t.muted})
		if c.Clicked(id) {
			w.revealSetting(h.page, h.key)
			c.RequestFrame()
			return
		}
	}
}

func (w *Window) drawCompactNav(c *gfx.Canvas, t chrome, p *preferences, r gfx.Rect, accent gfx.Color) {
	// A narrow window keeps both the cross-page search box and every page:
	// the pages become a row of short tabs under the search field. While a
	// search is active the hits replace the tabs so they can be clicked.
	search := gfx.Rect{X: 8, Y: r.Y + 2, Width: max(80, r.Width-16), Height: 28}
	w.drawSearchBox(c, t, search)
	if strings.TrimSpace(p.search) != "" {
		w.drawSearchHits(c, t, p, gfx.Rect{X: 8, Y: r.Y + 36, Width: max(80, r.Width-16), Height: r.Height - 40}, 36)
		return
	}
	tabs := pages()
	tabW := r.Width / float32(len(tabs))
	for i, pg := range tabs {
		row := gfx.Rect{X: float32(i) * tabW, Y: r.Y + 36, Width: tabW - 2, Height: max(20, r.Height-40)}
		id := navID("page." + pg.id)
		c.HitWithOptions(id, row, pg.label(), gfx.HitOptions{Role: gfx.RoleTab, Selected: p.page == pg.id})
		if p.page == pg.id {
			c.Rounded(row, 5, t.hover)
		}
		if c.Clicked(id) {
			w.selectPage(pg.id)
			c.RequestFrame()
			return
		}
		style := gfx.TextStyle{Size: 11, Color: t.text}
		if p.page == pg.id {
			style.Weight = 600
		}
		if c.TextWidthWeight(pg.label(), style.Size, style.Weight) <= row.Width-8 {
			c.LabelCenter(pg.label(), row, style)
		} else {
			c.Clip(row)
			c.LabelOrEllipsis(pg.label(), gfx.Rect{X: row.X + 4, Y: row.Y, Width: row.Width - 8, Height: row.Height}, style)
			c.Unclip()
		}
	}
}

func (w *Window) revealSetting(page, key string) {
	w.selectPage(page)
	p := w.prefs
	p.search = ""
	p.revealKey = key
	p.revealAt = time.Now()
	p.revealPending = true
	w.resetEditor("search")
	w.inv.Invalidate()
}
