package desktop

import (
	"strings"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/icons"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

func (pg *pageCtx) appearancePage() {
	w := pg.w
	p := pg.p
	s := &w.settings
	pg.drawPreview()

	pg.section(locales.AppearanceFace(), func() {
		opts := popupOptions(
			"system", locales.FollowSystem(),
			"light", locales.Light(),
			"dark", locales.Dark(),
		)
		for _, name := range uiThemes {
			opts = append(opts, popupOption{value: name, label: name})
		}
		pg.selectField("theme", locales.Theme(), locales.ThemeNote(), "theme", s.Theme, opts)
		pg.selectField("gpuAcceleration", locales.GpuAcceleration(), locales.GpuAccelerationNote(), "gpuAcceleration", s.GPUAcceleration, popupOptions(
			"auto", locales.GpuAuto(),
			"off", locales.GpuOff(),
		))
		pg.field("backgroundOpacity", locales.BackgroundOpacity(), w.backgroundOpacityNote(), func(r gfx.Rect) {
			pg.stepper(r, "backgroundOpacity", locales.BackgroundOpacity(), float32(s.BackgroundOpacity), .3, 1, .05, formatNumber(float32(s.BackgroundOpacity)), func(v float32) {
				w.settings.BackgroundOpacity = float64(v)
				w.apply(w.settings)
			})
		})
	})
	pg.section(locales.AppearanceType(), func() {
		note := locales.FontNote()
		if diag, _ := w.fontNote(); diag != "" {
			note = diag
		}
		pg.field("font", locales.Font(), note, func(r gfx.Rect) {
			add := gfx.Rect{X: r.X + r.Width - 34, Y: r.Y, Width: 34, Height: r.Height}
			field := gfx.Rect{X: r.X, Y: r.Y, Width: r.Width - 40, Height: r.Height}
			pg.text(field, "font.family", locales.Font(), store.DefaultFontFamily(), s.Font.Family, false)
			if pg.t.icon(pg.c, prefsID("font.add"), add.X, add.Y, add.Width, locales.FontAdd(), icons.AddLine) {
				opts, selected := w.fontFamilyOptions("")
				p.popup = &prefsPopup{kind: "fontFamily", options: opts, selected: selected, anchor: add}
				pg.c.RequestFrame()
			}
		})
		weights := []string{
			locales.WeightThin(), locales.WeightExtraLight(), locales.WeightLight(),
			locales.WeightRegular(), locales.WeightMedium(), locales.WeightSemiBold(),
			locales.WeightBold(), locales.WeightExtraBold(), locales.WeightBlack(),
		}
		wopts := make([]popupOption, 0, len(weights))
		for i, name := range weights {
			v := (i + 1) * 100
			wopts = append(wopts, popupOption{value: formatNumber(float32(v)), label: formatNumber(float32(v)) + " · " + name})
		}
		pg.selectField("font.weight", locales.FontWeight(), locales.FontWeightNote(), "fontWeight", formatNumber(float32(s.Font.Weight)), wopts)
		pg.field("font.size", locales.FontSize(), locales.FontSizeNote(), func(r gfx.Rect) {
			pg.stepper(r, "font.size", locales.FontSize(), s.Font.Size, 6, 48, 1, formatNumber(s.Font.Size), func(v float32) {
				w.settings.Font.Size = v
				w.apply(w.settings)
			})
		})
		pg.field("font.lineHeight", locales.LineHeight(), locales.LineHeightNote(), func(r gfx.Rect) {
			pg.stepper(r, "font.lineHeight", locales.LineHeight(), s.Font.LineHeight, .8, 2.4, .1, formatNumber(s.Font.LineHeight), func(v float32) {
				w.settings.Font.LineHeight = v
				w.apply(w.settings)
			})
		})
		pg.field("padding", locales.Padding(), locales.PaddingNote(), func(r gfx.Rect) {
			half := (r.Width - 26) / 2
			left := gfx.Rect{X: r.X, Y: r.Y, Width: half, Height: r.Height}
			right := gfx.Rect{X: r.X + half + 26, Y: r.Y, Width: half, Height: r.Height}
			pg.stepper(left, "padding.x", locales.Padding()+" X", s.Padding.X, 0, 64, 1, formatNumber(s.Padding.X), func(v float32) {
				w.settings.Padding.X = v
				w.apply(w.settings)
			})
			pg.c.LabelCenter("×", gfx.Rect{X: r.X + half + 4, Y: r.Y, Width: 18, Height: r.Height}, gfx.TextStyle{Size: 12, Color: pg.t.muted})
			pg.stepper(right, "padding.y", locales.Padding()+" Y", s.Padding.Y, 0, 64, 1, formatNumber(s.Padding.Y), func(v float32) {
				w.settings.Padding.Y = v
				w.apply(w.settings)
			})
		})
		pg.selectField("paddingColor", locales.PaddingColor(), locales.PaddingColorNote(), "paddingColor", s.PaddingColor, []popupOption{
			{value: "background", label: locales.WindowBackground()},
			{value: "extend", label: locales.NearbyCells()},
			{value: "always", label: locales.AlwaysCells()},
		})
	})
	pg.section(locales.AppearanceCursor(), func() {
		cursorRow := pg.field("cursorShape", locales.Cursor(), locales.CursorNote(), func(r gfx.Rect) {
			sel := gfx.Rect{X: r.X, Y: r.Y, Width: min(float32(160), r.Width*.55), Height: r.Height}
			pg.selectControl(sel, "cursorShape", locales.Cursor(), "cursorShape", s.CursorShape, []popupOption{
				{value: "bar", label: locales.Bar()},
				{value: "block", label: locales.Block()},
				{value: "underline", label: locales.Underline()},
			})
			sw := gfx.Rect{X: sel.X + sel.Width + 14, Y: r.Y, Width: r.Width - sel.Width - 14, Height: r.Height}
			pg.c.Label(locales.Blink(), gfx.Rect{X: sw.X, Y: sw.Y, Width: sw.Width - 46, Height: sw.Height}, gfx.TextStyle{Size: 12, Color: pg.t.muted})
			if pg.switchControl(sw, "cursorBlink", locales.Blink(), s.CursorBlink) {
				w.settings.CursorBlink = !w.settings.CursorBlink
				w.apply(w.settings)
				pg.c.RequestFrame()
			}
		})
		// The cursor shape and its Blink switch share one row: the search
		// index names both cursorShape and cursorBlink, and both scroll here.
		pg.rows["cursorBlink"] = cursorRow
		pg.field("pointerText", locales.Pointer(), locales.PointerNote(), func(r gfx.Rect) {
			pg.c.Label(locales.PointerIBeam(), gfx.Rect{X: r.X, Y: r.Y, Width: r.Width - 46, Height: r.Height}, gfx.TextStyle{Size: 12, Color: pg.t.muted})
			if pg.switchControl(r, "pointerText", locales.Pointer(), s.PointerText) {
				w.settings.PointerText = !w.settings.PointerText
				w.apply(w.settings)
				pg.c.RequestFrame()
			}
		})
		pg.field("minimumContrast", locales.MinimumContrast(), locales.MinimumContrastNote(), func(r gfx.Rect) {
			pg.stepper(r, "minimumContrast", locales.MinimumContrast(), s.MinimumContrast, 0, 21, .5, formatNumber(s.MinimumContrast), func(v float32) {
				w.settings.MinimumContrast = v
				w.apply(w.settings)
			})
		})
	})
	pg.section(locales.ColorSchemes(), func() {
		pg.field("colorScheme", locales.Scheme(), locales.ColorSchemeNote(), func(r gfx.Rect) {
			bg, fg := w.schemeSwatch(s.ColorScheme)
			bg, fg = w.fade(bg), w.fade(fg)
			sw := gfx.Rect{X: r.X, Y: r.Y + (r.Height-22)/2, Width: 26, Height: 22}
			pg.c.Rounded(sw, 4, bg)
			pg.c.RoundedBorder(sw, 4, 1, withAlpha(fg, .4), bg)
			pg.c.Rounded(gfx.Rect{X: sw.X + 8, Y: sw.Y + 10, Width: 10, Height: 2}, 1, fg)
			copyW := min(float32(184), r.Width-40)
			copyBtn := gfx.Rect{X: r.X + r.Width - copyW, Y: r.Y, Width: copyW, Height: r.Height}
			name := s.ColorScheme
			if name == "" {
				name = locales.Scheme()
			}
			pg.c.LabelOrEllipsis(name, gfx.Rect{X: sw.X + 34, Y: r.Y, Width: max(10, copyBtn.X-sw.X-42), Height: r.Height}, gfx.TextStyle{Size: 13, Color: pg.t.text})
			if overlayButton(pg.c, pg.t, prefsID("button.scheme-copy"), copyBtn, locales.SchemeCopy(), false, false) {
				w.copyScheme()
				pg.c.RequestFrame()
			}
		})
		pg.schemePicker()
	})
}

// backgroundOpacityNote tells the appearance page whether the configured
// opacity is actually active on this desktop.
func (w *Window) backgroundOpacityNote() string {
	if w.transparencyInactive() {
		return locales.BackgroundOpacityInactive()
	}
	return locales.BackgroundOpacityNote()
}

func (w *Window) fontNote() (string, bool) {
	s := w.settings
	if strings.TrimSpace(s.Font.Family) == "" {
		return "", false
	}
	cat, ok := w.currentFontCatalog()
	if !ok {
		return "", false
	}
	choice := selectFontChoice(cat, s.Font.Family)
	primary := choice.Primary
	var parts []string
	switch {
	case choice.Proportional != "":
		parts = append(parts, locales.FontWideFirst(choice.Proportional, primary))
	case choice.SystemFallback:
		parts = append(parts, locales.FontNoneUsable())
	}
	if len(choice.Missing) > 0 {
		parts = append(parts, locales.FontMissing(strings.Join(choice.Missing, ", "), primary))
	}
	if len(choice.Invalid) > 0 {
		parts = append(parts, locales.FontInvalid(strings.Join(choice.Invalid, ", "), primary))
	}
	if len(choice.Truncated) > 0 {
		parts = append(parts, locales.FontTooMany(strings.Join(choice.Truncated, ", ")))
	}
	if len(parts) == 0 {
		return "", false
	}
	danger := choice.Proportional != "" || choice.SystemFallback
	return strings.Join(parts, " "), danger
}

// fontFamilyOptions builds the font picker's menu from the current catalog and
// selects current (or the settings' first name when current is empty).
func (w *Window) fontFamilyOptions(current string) ([]popupOption, int) {
	if current == "" {
		if names := store.FontNames(w.settings.Font.Family); len(names) > 0 {
			current = names[0]
		}
	}
	families := w.monoFamilies()
	opts := make([]popupOption, 0, len(families)+1)
	selected := 0
	found := false
	for i, f := range families {
		opts = append(opts, popupOption{value: f, label: f})
		if strings.EqualFold(current, f) {
			selected, found = i, true
		}
	}
	opts = append(opts, popupOption{value: store.EmptyFontFamily, label: locales.FontGeneric()})
	if !found && strings.EqualFold(current, store.EmptyFontFamily) {
		selected = len(opts) - 1
	}
	return opts, selected
}

// refreshFontPopup rebuilds an open font menu when the catalog arrives, keeping
// the selected value and scroll position (the scroll is clamped so the choice
// stays visible).
func (w *Window) refreshFontPopup() {
	p := w.prefs
	if p == nil || p.popup == nil || p.popup.kind != "fontFamily" {
		return
	}
	current := ""
	if p.popup.selected >= 0 && p.popup.selected < len(p.popup.options) {
		current = p.popup.options[p.popup.selected].value
	}
	oldScroll := p.popup.scroll
	opts, selected := w.fontFamilyOptions(current)
	p.popup.options = opts
	p.popup.selected = selected
	p.popup.scroll = oldScroll
	w.scrollPopup()
}

func (w *Window) hasCustomScheme(name string) bool {
	for _, s := range w.settings.Schemes {
		if strings.EqualFold(s.Name, name) {
			return true
		}
	}
	return false
}

func (pg *pageCtx) schemePicker() {
	w := pg.w
	p := pg.p
	t := pg.t
	search := gfx.Rect{X: pg.x + 16, Y: pg.y + 8, Width: pg.width - 32, Height: 32}
	pg.text(search, "scheme.search", locales.SchemeSearch(), locales.SchemeSearch(), p.schemeFilter, false)
	list := gfx.Rect{X: pg.x + 16, Y: search.Y + 40, Width: pg.width - 32, Height: 240}
	p.schemeRect = list
	pg.c.Rounded(list, 6, t.background)
	pg.c.RoundedBorder(list, 6, 1, t.cardLine, t.background)
	filter := strings.ToLower(strings.TrimSpace(p.schemeFilter))
	names := w.schemeList()
	filtered := make([]string, 0, len(names))
	for _, name := range names {
		if filter == "" || strings.Contains(strings.ToLower(name), filter) {
			filtered = append(filtered, name)
		}
	}
	const rowH float32 = 28
	visible := int(list.Height/rowH) - 1
	if visible < 1 {
		visible = 1
	}
	maxOffset := max(float32(0), float32(len(filtered)-visible)*rowH)
	p.schemeMax = maxOffset
	p.offset[scrollSchemes] = clampScroll(p.offset[scrollSchemes], maxOffset)
	if len(filtered) == 0 {
		pg.c.Label(locales.SchemeNone(), gfx.Rect{X: list.X + 10, Y: list.Y + 8, Width: list.Width - 20, Height: 20}, gfx.TextStyle{Size: 12, Color: t.muted})
	}
	offset := p.offset[scrollSchemes]
	first := int(offset / rowH)
	if first > len(filtered) {
		first = len(filtered)
	}
	pg.c.Clip(list)
	for i := first; i < len(filtered) && i < first+visible+1; i++ {
		name := filtered[i]
		y := list.Y + float32(i-first)*rowH - float32(int(offset)%int(rowH))
		if y+rowH < list.Y {
			continue
		}
		row := gfx.Rect{X: list.X + 3, Y: y, Width: list.Width - 6, Height: rowH}
		id := prefsID("scheme." + name)
		custom := w.hasCustomScheme(name)
		selected := strings.EqualFold(name, w.settings.ColorScheme)
		pg.c.HitWithOptions(id, row, name, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected})
		if selected {
			pg.c.Rounded(row, 5, t.hover)
		} else if pg.c.Hovered() == id {
			pg.c.Rounded(row, 5, t.surface)
		}
		bg, fg := w.schemeSwatch(name)
		bg, fg = w.fade(bg), w.fade(fg)
		sw := gfx.Rect{X: row.X + 6, Y: row.Y + 8, Width: 16, Height: 12}
		pg.c.Rounded(sw, 3, bg)
		pg.c.RoundedBorder(sw, 3, 1, withAlpha(fg, .4), bg)
		pg.c.Rounded(gfx.Rect{X: sw.X + 5, Y: sw.Y + 5, Width: 6, Height: 2}, 1, fg)
		nameRect := gfx.Rect{X: sw.X + 24, Y: row.Y, Width: row.Width - 46, Height: rowH}
		if custom {
			nameRect.Width -= 24
			rem := gfx.Rect{X: row.X + row.Width - 26, Y: row.Y + 4, Width: 22, Height: 20}
			remID := prefsID("scheme-remove." + name)
			pg.c.HitWithOptions(remID, rem, locales.SchemeRemove(), gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
			if pg.c.Hovered() == remID || selected {
				pg.c.Rounded(rem, 4, t.surface)
				pg.c.DrawIcon(icons.CloseLine, gfx.Rect{X: rem.X + 5, Y: rem.Y + 4, Width: 12, Height: 12}, t.muted)
			}
			if pg.c.Clicked(remID) {
				w.removeScheme(name)
				pg.c.RequestFrame()
				return
			}
		}
		style := gfx.TextStyle{Size: 13, Color: t.text}
		if selected {
			style.Weight = 600
		}
		pg.c.LabelOrEllipsis(name, nameRect, style)
		if pg.c.Clicked(id) {
			w.pickScheme(name)
			pg.c.RequestFrame()
			return
		}
	}
	pg.c.Unclip()
	// A slim scrollbar shows where the list is when it overflows.
	if maxOffset > 0 {
		track := gfx.Rect{X: list.X + list.Width - 4, Y: list.Y + 4, Width: 2, Height: list.Height - 8}
		pg.c.Rounded(track, 1, t.cardLine)
		visibleFrac := float32(visible) / float32(len(filtered))
		thumbH := max(float32(16), track.Height*visibleFrac)
		thumbY := track.Y + (track.Height-thumbH)*(offset/maxOffset)
		pg.c.Rounded(gfx.Rect{X: track.X, Y: thumbY, Width: 2, Height: thumbH}, 1, t.muted)
	}
	pg.rows["colorScheme"] = list.Y + pg.scroll - pg.body.Y
	pg.y = list.Y + list.Height + 12
	pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)
}
