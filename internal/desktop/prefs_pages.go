package desktop

import (
	"sort"
	"strings"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/action"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

func autonym(tag string) string {
	switch tag {
	case "en":
		return "English"
	case "zh-Hans":
		return "简体中文"
	}
	return tag
}

func deviceLabel(device string) string {
	if device == "" {
		return locales.SystemProfile()
	}
	return locales.SystemProfileOf(device)
}

func offersProfile(opts []popupOption, id string) bool {
	if id == "" {
		return true
	}
	for _, o := range opts {
		if o.value == id {
			return true
		}
	}
	return false
}

func (pg *pageCtx) generalPage() {
	w := pg.w
	s := &w.settings
	pg.section(locales.GeneralStartup(), func() {
		opts := popupOptions("", deviceLabel(w.device.Name))
		for _, pr := range w.profiles {
			if !pr.Hidden {
				opts = append(opts, popupOption{value: pr.ID, label: pr.Name})
			}
		}
		offered := s.DefaultProfile
		if !offersProfile(opts, offered) {
			offered = ""
		}
		pg.selectField("defaultProfile", locales.DefaultProfile(), locales.DefaultProfileNote(), "defaultProfile", offered, opts)
		langs := popupOptions("", locales.SystemLanguage())
		for _, tag := range locales.Catalog.Languages() {
			langs = append(langs, popupOption{value: tag, label: autonym(tag)})
		}
		pg.selectField("language", locales.Language(), locales.LanguageNote(), "language", s.Language, langs)
		pg.textField("startDirectory", locales.StartDirectory(), locales.StartDirectoryNote(), locales.StartDirectory(), store.DefaultHomeHint(), s.StartDirectory)
	})
	pg.section(locales.GeneralWindow(), func() {
		pg.selectField("newTabPosition", locales.NewTabPosition(), locales.NewTabPositionNote(), "newTabPosition", s.NewTabPosition, popupOptions(
			"last", locales.AfterLastTab(),
			"first", locales.BeforeFirstTab(),
		))
		pg.selectField("tabWidth", locales.TabWidth(), locales.TabWidthNote(), "tabWidth", s.TabWidth, popupOptions(
			"equal", locales.AllTheSame(),
			"compact", locales.AsWideAsName(),
		))
		pg.switchField("titleFromActiveTerminal", locales.TitleFollowsPane(), locales.TitleFollowsPaneNote(), s.TitleFromActiveTerminal, func(v bool) {
			w.settings.TitleFromActiveTerminal = v
			w.apply(w.settings)
		})
		pg.switchField("alwaysOnTop", locales.AlwaysOnTop(), locales.AlwaysOnTopNote(), s.AlwaysOnTop, func(v bool) {
			w.settings.AlwaysOnTop = v
			w.apply(w.settings)
		})
		pg.field("maxPanes", locales.PanesPerTab(), locales.PanesPerTabNote(), func(r gfx.Rect) {
			pg.stepper(r, "maxPanes", locales.PanesPerTab(), float32(s.MaxPanes), 0, 32, 1, formatNumber(float32(s.MaxPanes)), func(v float32) {
				w.settings.MaxPanes = int(v)
				w.apply(w.settings)
			})
		})
	})
	pg.section(locales.GeneralClose(), func() {
		pg.switchField("closeOnLastTab", locales.CloseOnLastTab(), locales.CloseOnLastTabNote(), s.CloseOnLastTab, func(v bool) {
			w.settings.CloseOnLastTab = v
			w.apply(w.settings)
		})
		pg.selectField("confirmClose", locales.ConfirmClose(), locales.ConfirmCloseNote(), "confirmClose", string(s.ConfirmClose), []popupOption{
			{value: string(store.ConfirmRunning), label: locales.WhileProgramRuns()},
			{value: string(store.ConfirmAlways), label: locales.Always()},
			{value: string(store.ConfirmNever), label: locales.Never()},
		})
		pg.switchField("confirmCloseWindow", locales.ConfirmCloseWindow(), locales.ConfirmCloseWindowNote(), s.ConfirmCloseWindow, func(v bool) {
			w.settings.ConfirmCloseWindow = v
			w.apply(w.settings)
		})
	})
}

func (pg *pageCtx) interactionPage() {
	w := pg.w
	s := &w.settings
	pg.section(locales.InteractionMouse(), func() {
		pg.switchField("copyOnSelect", locales.CopyOnSelect(), locales.CopyOnSelectNote(), s.CopyOnSelect, func(v bool) {
			w.settings.CopyOnSelect = v
			w.apply(w.settings)
		})
		pg.selectField("rightClick", locales.RightClick(), locales.RightClickNote(), "rightClick", s.RightClick, []popupOption{
			{value: "copyOrPaste", label: locales.CopyOrPaste()},
			{value: "paste", label: locales.Paste()},
			{value: "menu", label: locales.Menu()},
			{value: "nothing", label: locales.Nothing()},
		})
		pg.switchField("rightClickCopyPastePriority", locales.RightClickCopyPastePriority(), locales.RightClickCopyPastePriorityNote(), s.RightClickCopyPastePriority, func(v bool) {
			w.settings.RightClickCopyPastePriority = v
			w.apply(w.settings)
		})
		pg.switchField("links", locales.Links(), locales.LinksNote(), s.Links.Open, func(v bool) {
			w.settings.Links.Open = v
			w.apply(w.settings)
		})
		for _, link := range []struct {
			key, title, note string
			value            *bool
		}{
			{"linksProgram", locales.LinksProgram(), locales.LinksProgramNote(), &s.Links.Program},
			{"linksURL", locales.LinksURL(), locales.LinksURLNote(), &s.Links.URL},
			{"linksPath", locales.LinksPath(), locales.LinksPathNote(), &s.Links.Path},
			{"linksHover", locales.LinksHover(), locales.LinksHoverNote(), &s.Links.Hover},
		} {
			key, title, note, current := link.key, link.title, link.note, *link.value
			pg.switchField(key, title, note, current, func(v bool) {
				switch key {
				case "linksProgram":
					w.settings.Links.Program = v
				case "linksURL":
					w.settings.Links.URL = v
				case "linksPath":
					w.settings.Links.Path = v
				case "linksHover":
					w.settings.Links.Hover = v
				}
				w.apply(w.settings)
			})
		}
		pg.field("scrollMultiplier", locales.ScrollMultiplier(), locales.ScrollMultiplierNote(), func(r gfx.Rect) {
			pg.stepper(r, "scrollMultiplier", locales.ScrollMultiplier(), s.ScrollMultiplier, .5, 5, .5, formatNumber(s.ScrollMultiplier), func(v float32) {
				w.settings.ScrollMultiplier = v
				w.apply(w.settings)
			})
		})
	})
	pg.section(locales.InteractionClipboard(), func() {
		pg.selectField("clipboardRead", locales.ClipboardRead(), locales.ClipboardReadNote(), "clipboardRead", s.ClipboardRead, []popupOption{
			{value: "deny", label: locales.Deny()},
			{value: "allow", label: locales.Allow()},
			{value: "ask", label: locales.Ask()},
		})
		pg.selectField("clipboardWrite", locales.ClipboardWrite(), locales.ClipboardWriteNote(), "clipboardWrite", s.ClipboardWrite, []popupOption{
			{value: "allow", label: locales.Allow()},
			{value: "deny", label: locales.Deny()},
		})
		pg.switchField("pasteMultilineConfirm", locales.PasteMultiline(), locales.PasteMultilineNote(), s.PasteMultilineConfirm, func(v bool) {
			w.settings.PasteMultilineConfirm = v
			w.apply(w.settings)
		})
	})
	pg.section(locales.InteractionBuffer(), func() {
		pg.field("scrollbackMB", locales.Scrollback(), locales.ScrollbackNote(), func(r gfx.Rect) {
			pg.stepper(r, "scrollbackMB", locales.Scrollback(), float32(s.ScrollbackMB), 0, 1024, 1, formatNumber(float32(s.ScrollbackMB))+" MB", func(v float32) {
				w.settings.ScrollbackMB = int(v)
				w.apply(w.settings)
			})
		})
	})
}

func (pg *pageCtx) advancedPage() {
	w := pg.w
	pg.section(locales.Shells(), func() {
		pg.field("probe", locales.ProbeAgain(), locales.ProbeAgainNote(), func(r gfx.Rect) {
			pg.button(gfx.Rect{X: r.X + r.Width - 120, Y: r.Y, Width: 120, Height: 32}, "probe", locales.Probe(), false, false, func() {
				w.askAdvanced("rediscover")
			})
		})
	})
	pg.section(locales.Folders(), func() {
		pg.field("settingsFolder", locales.SettingsFolder(), locales.SettingsFolderNote(), func(r gfx.Rect) {
			pg.button(gfx.Rect{X: r.X + r.Width - 96, Y: r.Y, Width: 96, Height: 32}, "settings-folder", locales.Open(), false, false, w.openSettingsFolder)
		})
		pg.field("programFolder", locales.ProgramFolder(), locales.ProgramFolderNote(), func(r gfx.Rect) {
			pg.button(gfx.Rect{X: r.X + r.Width - 96, Y: r.Y, Width: 96, Height: 32}, "program-folder", locales.Open(), false, false, w.openProgramFolder)
		})
	})
	pg.dangerSection(locales.Reset(), func() {
		pg.field("reset", locales.DeleteSettings(), locales.DeleteSettingsNote(), func(r gfx.Rect) {
			pg.button(gfx.Rect{X: r.X + r.Width - 180, Y: r.Y, Width: 180, Height: 32}, "reset", locales.DeleteAndRestart(), true, false, func() {
				w.askAdvanced("reset")
			})
		})
	})
}

func (pg *pageCtx) dangerSection(title string, body func()) {
	pg.c.Label(title, gfx.Rect{X: pg.x, Y: pg.y, Width: pg.width, Height: 20}, gfx.TextStyle{Size: 12, Weight: 600, Color: pg.t.danger})
	pg.y += 24
	start := pg.y
	body()
	end := pg.y
	if end > start {
		pg.cards = append(pg.cards, gfx.Rect{X: pg.x, Y: start, Width: pg.width, Height: end - start})
		// A danger tint is painted as a band over the card's top edge only in
		// the content layer; the card itself stays the normal surface.
		pg.c.Fill(gfx.Rect{X: pg.x, Y: start, Width: pg.width, Height: 2}, withAlpha(pg.t.danger, .45))
	}
	pg.y = end + 14
	pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)
}

// keyGroup is one heading of the actions page and the actions under it.
type keyGroup struct {
	title string
	ids   []string
}

func keyGroups(all []store.Keybinding) []keyGroup {
	order := map[string]int{}
	var titles []string
	rows := map[string][]string{}
	at := func(group string) {
		if _, ok := rows[group]; !ok {
			titles = append(titles, group)
		}
	}
	listed := map[string]bool{}
	for _, a := range action.All() {
		if _, ok := order[a.GroupKey]; !ok {
			order[a.GroupKey] = len(order)
		}
		at(a.GroupKey)
		rows[a.GroupKey] = append(rows[a.GroupKey], a.ID)
		listed[a.ID] = true
	}
	for _, kb := range all {
		if listed[kb.Action] || action.Group(kb.Action) != "" {
			continue
		}
		at(action.GroupOther)
		listed[kb.Action] = true
		rows[action.GroupOther] = append(rows[action.GroupOther], kb.Action)
	}
	sort.SliceStable(titles, func(i, j int) bool {
		ri, oki := order[titles[i]]
		rj, okj := order[titles[j]]
		if !oki {
			ri = len(order)
		}
		if !okj {
			rj = len(order)
		}
		return ri < rj
	})
	out := make([]keyGroup, 0, len(titles))
	for _, title := range titles {
		out = append(out, keyGroup{title: title, ids: rows[title]})
	}
	return out
}

func (pg *pageCtx) actionsPage() {
	w := pg.w
	p := pg.p
	groups := keyGroups(w.settings.Keybindings)
	changed := 0
	for _, g := range groups {
		for _, id := range g.ids {
			if w.actionChanged(id) {
				changed++
			}
		}
	}
	clashes := w.keyClashes()
	c := pg.c
	// Toolbar: filter, changed-only toggle and the conflict warning.
	toolbarH := float32(40)
	searchW := max(float32(160), pg.width-300)
	searchRect := gfx.Rect{X: pg.x, Y: pg.y, Width: searchW, Height: 32}
	pg.text(searchRect, "key.search", locales.KeySearch(), locales.KeySearch(), p.keyFilter, false)
	pg.rows["keySearch"] = searchRect.Y + pg.scroll - pg.body.Y
	only := gfx.Rect{X: pg.x + searchW + 10, Y: pg.y, Width: 170, Height: 32}
	cLabel := locales.OnlyChanged(changed)
	c.HitWithOptions(prefsID("button.only-changed"), only, locales.OnlyChanged(0), gfx.HitOptions{Role: gfx.RoleButton, Selected: p.onlyChanged})
	fill, ink := pg.t.background, pg.t.text
	if p.onlyChanged {
		fill, ink = pg.t.accent, pg.t.accentText
	} else if c.Hovered() == prefsID("button.only-changed") {
		fill = pg.t.hover
	}
	c.Rounded(only, 5, fill)
	c.RoundedBorder(only, 5, 1, pg.t.border, fill)
	c.LabelCenter(cLabel, only, gfx.TextStyle{Size: 12, Color: ink})
	if c.Clicked(prefsID("button.only-changed")) {
		p.onlyChanged = !p.onlyChanged
		c.RequestFrame()
	}
	pg.rows["onlyChanged"] = only.Y + pg.scroll - pg.body.Y
	if len(clashes) > 0 {
		c.LabelOrEllipsis(locales.KeysConflict(), gfx.Rect{X: only.X + only.Width + 10, Y: pg.y, Width: max(40, pg.x+pg.width-only.X-only.Width-10), Height: 32}, gfx.TextStyle{Size: 12, Color: pg.t.danger})
	}
	pg.y += toolbarH
	pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)

	query := strings.ToLower(strings.TrimSpace(p.keyFilter))
	folding := !p.numbered && query == "" && !p.onlyChanged
	listed := 0
	for _, g := range groups {
		var visible []string
		folded, more := 0, 0
		for _, id := range g.ids {
			if p.onlyChanged && !w.actionChanged(id) {
				continue
			}
			if query != "" && !keyMatches(id, w, query) {
				continue
			}
			if n, ok := action.Number(id); ok && n > 3 {
				more++
				if folding {
					folded++
					continue
				}
			}
			visible = append(visible, id)
		}
		if len(visible) == 0 && more == 0 {
			continue
		}
		listed++
		title := action.GroupTitle(g.title)
		pg.section(title, func() {
			for _, id := range visible {
				pg.keyRow(id, clashes)
			}
			if folded > 0 || more > 0 {
				row := gfx.Rect{X: pg.x + 16, Y: pg.y + 4, Width: pg.width - 32, Height: 34}
				label := locales.HideNumbered()
				if folded > 0 {
					label = locales.ShowNumbered(folded)
				}
				pg.button(row, "numbered."+g.title, label, false, false, func() {
					p.numbered = !p.numbered
				})
				pg.y += 44
				pg.c.Fill(gfx.Rect{X: pg.x + 12, Y: pg.y - 1, Width: pg.width - 24, Height: 1}, pg.t.cardLine)
			}
		})
	}
	if listed == 0 {
		pg.c.Label(locales.NoActions(), gfx.Rect{X: pg.x, Y: pg.y, Width: pg.width, Height: 24}, gfx.TextStyle{Size: 12, Color: pg.t.muted})
		pg.y += 32
	}
	// A card holding the restore-defaults button.
	pg.section("", func() {
		row := gfx.Rect{X: pg.x + 16, Y: pg.y + 8, Width: pg.width - 32, Height: 34}
		pg.button(row, "restore-defaults", locales.RestoreDefaults(), false, false, w.resetKeybindings)
		pg.rows["restoreDefaults"] = row.Y + pg.scroll - pg.body.Y
		pg.y += 50
	})
}

func keyMatches(id string, w *Window, query string) bool {
	if strings.Contains(strings.ToLower(id), query) || strings.Contains(strings.ToLower(action.Title(id)), query) {
		return true
	}
	for _, key := range keysOf(w.settings.Keybindings, id) {
		if strings.Contains(strings.ToLower(key), query) {
			return true
		}
	}
	return false
}

func (pg *pageCtx) keyRow(id string, clashes map[string]int) {
	w := pg.w
	p := pg.p
	t := pg.t
	keys := keysOf(w.settings.Keybindings, id)
	changed := w.actionChanged(id)
	rowH := float32(44)
	row := gfx.Rect{X: pg.x, Y: pg.y, Width: pg.width, Height: rowH}
	pg.reveal(id, row)
	pg.rows[id] = row.Y + pg.scroll - pg.body.Y
	cell := gfx.Rect{X: row.X + 12, Y: row.Y + 6, Width: min(float32(170), row.Width*.32), Height: 30}
	cellID := prefsID("key." + id)
	c := pg.c
	c.HitWithOptions(cellID, cell, action.Title(id), gfx.HitOptions{Role: gfx.RoleButton, Hint: strings.Join(keys, ", ")})
	c.Rounded(cell, 5, t.background)
	c.RoundedBorder(cell, 5, 1, t.border, t.background)
	shown := strings.Join(keys, " · ")
	ink := t.text
	clashing := false
	for _, key := range keys {
		if clashes[normalizeChord(key)] > 1 {
			ink = t.danger
			clashing = true
		}
	}
	if clashing {
		// A conflict marks the whole row, so it is the action, not only its
		// key cell, that reads as wrong.
		c.Rounded(row, 6, withAlpha(t.danger, .12))
	}
	switch {
	case p.recording == id:
		shown, ink = locales.PressKey(), t.accent
	case len(keys) == 0:
		shown, ink = locales.None(), t.muted
	}
	c.LabelOrEllipsis(shown, gfx.Rect{X: cell.X + 8, Y: cell.Y, Width: cell.Width - 16, Height: cell.Height}, gfx.TextStyle{Size: 12, Color: ink})
	if c.Clicked(cellID) {
		if p.recording == id {
			p.recording = ""
		} else {
			p.recording = id
		}
		c.RequestFrame()
	}
	titleX := cell.X + cell.Width + 12
	rightW := float32(0)
	remove := gfx.Rect{X: row.X + row.Width - 84, Y: row.Y + 6, Width: 72, Height: 30}
	rightW += 80
	reset := gfx.Rect{X: row.X + row.Width - 160, Y: row.Y + 6, Width: 72, Height: 30}
	rightW += 80
	badge := float32(0)
	if changed {
		badge = 56
		rightW += badge + 8
	}
	titleW := max(20, row.X+row.Width-titleX-rightW-10)
	titleInk := t.muted
	if clashing {
		titleInk = t.danger
	}
	c.LabelOrEllipsis(action.Title(id), gfx.Rect{X: titleX, Y: row.Y, Width: titleW, Height: rowH}, gfx.TextStyle{Size: 13, Color: titleInk})
	if changed {
		b := gfx.Rect{X: row.X + row.Width - rightW + 4, Y: row.Y + 11, Width: 52, Height: 22}
		c.Rounded(b, 4, withAlpha(t.warning, .16))
		c.LabelCenter(locales.Changed(), b, gfx.TextStyle{Size: 10, Color: t.warning})
	}
	if overlayButton(c, t, prefsID("resetkey."+id), reset, locales.ResetKey(), false, !changed) {
		w.resetKeybinding(id)
		c.RequestFrame()
		return
	}
	if overlayButton(c, t, prefsID("remove."+id), remove, locales.Remove(), false, len(keys) == 0) {
		w.removeKeybinding(id)
		c.RequestFrame()
		return
	}
	c.Fill(gfx.Rect{X: row.X + 12, Y: row.Y + rowH - 1, Width: row.Width - 24, Height: 1}, t.cardLine)
	pg.y += rowH
	pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)
}
