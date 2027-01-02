package desktop

import (
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/icons"
	"vivaterm/internal/profile"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

func (pg *pageCtx) profilesPage() {
	w := pg.w
	p := pg.p
	if p.editingID == "" && len(w.settings.Profiles) > 0 {
		w.selectFirstProfile()
	}
	origX, origW := pg.x, pg.width
	stacked := pg.width < 680
	listW := float32(250)
	if stacked {
		listW = pg.width
	}
	listTop := pg.y
	listH := min(float32(320), max(float32(220), pg.body.Height-24))
	if stacked {
		listH = 210
	}
	listCard := gfx.Rect{X: pg.x, Y: listTop, Width: listW, Height: listH}
	pg.cards = append(pg.cards, listCard)
	// The list card: add button, search field, and the profiles.
	inside := gfx.Rect{X: listCard.X + 8, Y: listCard.Y + 8, Width: listCard.Width - 16, Height: listCard.Height - 16}
	add := gfx.Rect{X: inside.X, Y: inside.Y, Width: inside.Width, Height: 30}
	if overlayButton(pg.c, pg.t, prefsID("button.add-profile"), add, locales.AddProfile(), false, false) {
		w.addProfile()
		pg.c.RequestFrame()
		return
	}
	search := gfx.Rect{X: inside.X, Y: add.Y + 36, Width: inside.Width, Height: 30}
	pg.text(search, "profile.search", locales.ProfileSearch(), locales.ProfileSearch(), p.profileFilter, false)
	viewport := gfx.Rect{X: inside.X, Y: search.Y + 36, Width: inside.Width, Height: max(float32(40), inside.Y+inside.Height-(search.Y+36))}
	p.profileRect = viewport
	filter := strings.ToLower(strings.TrimSpace(p.profileFilter))
	var listed []store.Profile
	for _, pr := range w.settings.Profiles {
		if filter == "" || strings.Contains(strings.ToLower(pr.Name), filter) {
			listed = append(listed, pr)
		}
	}
	const rowH float32 = 34
	visible := max(1, int(viewport.Height/rowH))
	maxOffset := max(float32(0), float32(len(listed)-visible)*rowH)
	p.profileMax = maxOffset
	p.offset[scrollProfiles] = clampScroll(p.offset[scrollProfiles], maxOffset)
	offset := p.offset[scrollProfiles]
	pg.c.Clip(viewport)
	first := int(offset / rowH)
	for i := first; i < len(listed) && i < first+visible+1; i++ {
		pr := listed[i]
		y := viewport.Y + float32(i-first)*rowH - float32(int(offset)%int(rowH))
		row := gfx.Rect{X: viewport.X + 1, Y: y, Width: viewport.Width - 2, Height: rowH}
		id := prefsID("profile." + pr.ID)
		pg.c.HitWithOptions(id, row, pr.Name, gfx.HitOptions{Role: gfx.RoleButton, Selected: pr.ID == p.editingID})
		if pr.ID == p.editingID {
			pg.c.Rounded(row, 6, pg.t.hover)
		} else if pg.c.Hovered() == id {
			pg.c.Rounded(row, 6, pg.t.surface)
		}
		mark := gfx.Rect{X: row.X + 8, Y: row.Y + 8, Width: 18, Height: 18}
		drawMark(pg.c, mark, pr.Icon, pr.Color, pg.t, pr.Command)
		ink := pg.t.text
		if pr.Hidden {
			ink = pg.t.muted
		}
		nameW := row.Width - 44
		badges := float32(0)
		if pr.Discovered {
			badges += 48
		}
		if pr.Hidden {
			badges += 50
		}
		pg.c.LabelOrEllipsis(pr.Name, gfx.Rect{X: mark.X + 26, Y: row.Y, Width: max(30, nameW-badges), Height: rowH}, gfx.TextStyle{Size: 13, Color: ink, Weight: 500})
		bx := row.X + row.Width - 6
		if pr.Hidden {
			badge := gfx.Rect{X: bx - 48, Y: row.Y + 8, Width: 48, Height: 18}
			pg.c.Rounded(badge, 4, pg.t.background)
			pg.c.LabelCenter(locales.HiddenProfile(), badge, gfx.TextStyle{Size: 10, Color: pg.t.muted})
			bx -= 54
		}
		if pr.Discovered {
			badge := gfx.Rect{X: bx - 46, Y: row.Y + 8, Width: 46, Height: 18}
			pg.c.Rounded(badge, 4, pg.t.background)
			pg.c.LabelCenter(locales.BuiltIn(), badge, gfx.TextStyle{Size: 10, Color: pg.t.muted})
		}
		if pg.c.Clicked(id) {
			pg.c.Unclip()
			w.selectProfile(pr.ID)
			pg.c.RequestFrame()
			return
		}
	}
	pg.c.Unclip()
	// Place the profile fields beside the list, or under it when narrow.
	if stacked {
		pg.x = origX
		pg.width = origW
		pg.y = listTop + listH + 16
	} else {
		pg.x = origX + listW + 20
		pg.width = max(240, origW-listW-20)
		pg.y = listTop
	}
	pg.profileFields()
}

func (pg *pageCtx) profileFields() {
	w := pg.w
	pr := w.currentProfile()
	if pr == nil {
		card := gfx.Rect{X: pg.x, Y: pg.y, Width: pg.width, Height: 60}
		pg.cards = append(pg.cards, card)
		pg.c.Label(locales.SelectProfile(), gfx.Rect{X: card.X + 16, Y: card.Y + 18, Width: card.Width - 32, Height: 22}, gfx.TextStyle{Size: 12, Color: pg.t.muted})
		pg.y += 74
		pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)
		return
	}
	id := pr.ID
	pg.section("", func() {
		pg.textField("profile.name", locales.Name(), "", locales.Name(), "", pr.Name)
		if pr.Discovered {
			pg.field("profile.command", locales.CommandLine(), locales.DiscoveredProfileNote(), func(r gfx.Rect) {
				pg.text(r, "profile.command", locales.CommandLine(), store.DefaultShellHint(), pr.Command, true)
			})
		} else {
			note := locales.CommandLineNote()
			pg.field("profile.command", locales.CommandLine(), note, func(r gfx.Rect) {
				pg.text(r, "profile.command", locales.CommandLine(), store.DefaultShellHint(), pr.Command, false)
			})
		}
		pg.profileArgs(pr)
		pg.textField("profile.dir", locales.StartDirectory(), locales.ProfileStartNote(), locales.StartDirectory(), store.DefaultHomeHint(), pr.Dir)
		pg.profileIcon(pr)
		pg.field("profile.color", locales.IconColor(), locales.IconColorNote(), func(r gfx.Rect) {
			sw := gfx.Rect{X: r.X, Y: r.Y + (r.Height-22)/2, Width: 22, Height: 22}
			pg.c.Rounded(sw, 4, pg.t.background)
			if col, ok := colorOf(pr.Color); ok {
				pg.c.Rounded(sw, 4, w.fade(col))
			}
			pg.c.RoundedBorder(sw, 4, 1, pg.t.border, pg.t.background)
			field := gfx.Rect{X: r.X + 30, Y: r.Y, Width: min(float32(180), r.Width-30), Height: r.Height}
			pg.text(field, "profile.color", locales.IconColor(), "#rrggbb", pr.Color, false)
		})
		pg.switchField("profile.hidden", locales.Hidden(), locales.HiddenNote(), pr.Hidden, func(v bool) {
			if cur := w.profileByID(id); cur != nil {
				cur.Hidden = v
				w.apply(w.settings)
			}
		})
	})
	// The buttons under the fields.
	by := pg.y
	bx := pg.x
	addButton := func(key, title string, primary bool, click func()) {
		width := pg.c.TextWidthWeight(title, 13, 500) + 28
		r := gfx.Rect{X: bx, Y: by, Width: width, Height: 32}
		if overlayButton(pg.c, pg.t, prefsID("profile-btn."+key), r, title, primary, false) {
			click()
			pg.c.RequestFrame()
		}
		bx += width + 8
	}
	addButton("duplicate", locales.Duplicate(), false, func() { w.duplicateProfile(id) })
	if pr.Discovered {
		addButton("reset", locales.ResetProfile(), false, func() { w.resetProfile(id) })
	}
	addButton("hide", locales.Hidden(), false, func() { w.hideProfile(id) })
	if !pr.Discovered {
		addButton("remove", locales.Remove(), false, func() { w.removeProfile(id) })
	}
	pg.y = by + 44
	pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)
}

func (pg *pageCtx) profileArgs(pr *store.Profile) {
	p := pg.p
	rowStart := pg.y
	titleY := pg.y + 12
	pg.reveal("profile.args", gfx.Rect{X: pg.x, Y: rowStart, Width: pg.width, Height: 40})
	pg.c.Label(locales.Arguments(), gfx.Rect{X: pg.x + 16, Y: titleY, Width: pg.width - 32, Height: 20}, gfx.TextStyle{Size: 13, Weight: 500, Color: pg.t.text})
	pg.c.LabelOrEllipsis(locales.ArgumentsNote(), gfx.Rect{X: pg.x + 16, Y: titleY + 20, Width: pg.width - 32, Height: 18}, gfx.TextStyle{Size: 12, Color: pg.t.muted})
	pg.y += 56
	removed := -1
	for n := range pr.Args {
		key := "profile.arg." + strconv.Itoa(n)
		row := gfx.Rect{X: pg.x + 16, Y: pg.y, Width: pg.width - 32, Height: 36}
		remove := gfx.Rect{X: row.X + row.Width - 30, Y: row.Y + 2, Width: 30, Height: 30}
		field := gfx.Rect{X: row.X, Y: row.Y + 1, Width: row.Width - 38, Height: 32}
		pg.text(field, key, locales.Arguments()+" "+strconv.Itoa(n+1), "", pr.Args[n], false)
		rid := prefsID("arg-remove." + strconv.Itoa(n))
		if pg.t.icon(pg.c, rid, remove.X, remove.Y, remove.Width, locales.Remove(), icons.CloseLine) {
			removed = n
		}
		pg.y += 40
		if removed >= 0 {
			break
		}
	}
	if removed >= 0 && removed < len(pr.Args) {
		pr.Args = append(pr.Args[:removed], pr.Args[removed+1:]...)
		p.resetProfileEditors()
		pg.c.RequestFrame()
	}
	add := gfx.Rect{X: pg.x + 16, Y: pg.y + 2, Width: 120, Height: 30}
	if overlayButton(pg.c, pg.t, prefsID("button.add-arg"), add, locales.Arguments()+" +", false, false) {
		pr.Args = append(pr.Args, "")
		p.resetProfileEditors()
		pg.c.RequestFrame()
	}
	pg.y += 40
	pg.c.Fill(gfx.Rect{X: pg.x + 12, Y: pg.y - 1, Width: pg.width - 24, Height: 1}, pg.t.cardLine)
	pg.rows["profile.args"] = rowStart + pg.scroll - pg.body.Y
	pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)
}

func (pg *pageCtx) profileIcon(pr *store.Profile) {
	w := pg.w
	start := pg.y
	pg.reveal("profile.icon", gfx.Rect{X: pg.x, Y: start, Width: pg.width, Height: 40})
	pg.c.Label(locales.Icon(), gfx.Rect{X: pg.x + 16, Y: start + 12, Width: pg.width - 32, Height: 20}, gfx.TextStyle{Size: 13, Weight: 500, Color: pg.t.text})
	pg.c.LabelOrEllipsis(locales.IconNote(), gfx.Rect{X: pg.x + 16, Y: start + 32, Width: pg.width - 32, Height: 18}, gfx.TextStyle{Size: 12, Color: pg.t.muted})
	y := start + 56
	const chip float32 = 30
	const gap float32 = 6
	x := pg.x + 16
	right := pg.x + pg.width - 16
	glyph := profile.Glyph(pr.Icon)
	auto := glyph == "" && profile.IconKey(pr.Icon) == ""
	drawChip := func(key, label string, chosen bool, command string) {
		if x+chip > right {
			x = pg.x + 16
			y += chip + gap
		}
		r := gfx.Rect{X: x, Y: y, Width: chip, Height: chip}
		id := prefsID("icon." + key)
		pg.c.HitWithOptions(id, r, label, gfx.HitOptions{Role: gfx.RoleButton, Selected: chosen})
		pg.c.Rounded(r, 6, pg.t.background)
		border := pg.t.border
		if chosen {
			border = pg.t.accent
		}
		bw := float32(1)
		if chosen {
			bw = 2
		}
		pg.c.RoundedBorder(r, 6, bw, border, pg.t.background)
		drawMark(pg.c, gfx.Rect{X: r.X + 6, Y: r.Y + 6, Width: 18, Height: 18}, key, pr.Color, pg.t, command)
		if pg.c.Clicked(id) {
			w.setProfileIcon(pr.ID, key)
			pg.c.RequestFrame()
		}
		x += chip + gap
	}
	drawChip("", locales.IconAuto(), auto, pr.Command)
	for _, preset := range profile.Presets() {
		label := preset.Shape + " · " + preset.Name
		chosen := glyph == "" && profile.IconKey(pr.Icon) == preset.Key
		drawChip(preset.Key, label, chosen, pr.Command)
	}
	// The character box beside the shapes: a character is a mark of its own.
	if x+90 > right {
		x = pg.x + 16
		y += chip + gap
	}
	gr := gfx.Rect{X: x, Y: y, Width: 88, Height: chip}
	pg.text(gr, "profile.glyph", locales.IconGlyph(), locales.IconGlyph(), glyph, false)
	pg.y = y + chip + 14
	pg.c.Fill(gfx.Rect{X: pg.x + 12, Y: pg.y - 1, Width: pg.width - 24, Height: 1}, pg.t.cardLine)
	pg.rows["profile.icon"] = start + pg.scroll - pg.body.Y
	pg.maxY = max(pg.maxY, pg.y-pg.body.Y+pg.scroll)
}
