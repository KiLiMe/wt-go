package desktop

import (
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/icons"
	"vivaterm/internal/pane"
	"vivaterm/locales"
)

func (w *Window) drawStripTabs(c *gfx.Canvas, t chrome, g *stripGeometry) {
	if len(g.tabs) == 0 || g.viewport.Width <= 0 {
		return
	}
	// A press may close a tab while the event pass is still painting the
	// strip; draw the frame's snapshot rather than indexing the mutated set.
	tabs := append([]*pane.Tab(nil), w.tabs.Tabs...)
	c.Clip(g.viewport)
	defer c.Unclip()

	for i, tg := range g.tabs {
		if i == 0 || i == g.active || i-1 == g.active {
			continue
		}
		line := gfx.Rect{X: tg.rect.X - tabLineRoom, Y: 15, Width: tabLineRoom, Height: 16}
		if vis := intersectRect(line, g.viewport); vis.Width > 0 {
			c.Fill(vis, t.line)
		}
	}
	for _, tg := range g.tabs {
		if tg.index < 0 || tg.index >= len(tabs) || tabs[tg.index] == nil {
			continue
		}
		vis := intersectRect(tg.rect, g.viewport)
		if vis.Width <= 0 {
			continue
		}
		w.drawStripTab(c, t, g, tg, tabs[tg.index], vis)
	}

	if d := w.tabDrag; d != nil && d.moved && !d.canceled && d.drop >= 0 && d.drop < len(g.tabs) && d.drop != d.from {
		target := g.tabs[d.drop]
		x := target.rect.X - 1.5
		if d.from < d.drop {
			x = target.rect.Right() - 1.5
		}
		indicator := gfx.Rect{X: x, Y: 6, Width: 3, Height: 26}
		if vis := intersectRect(indicator, g.viewport); vis.Width > 0 {
			c.Rounded(vis, 1.5, t.accent)
		}
	}
}

func (w *Window) drawStripTab(c *gfx.Canvas, t chrome, g *stripGeometry, tg stripTabGeom, tab *pane.Tab, vis gfx.Rect) {
	id, closeID := w.tabControlIDs(tab)
	name := w.tabName(tab)
	active := tg.index == g.active
	closeHovered := c.Hovered() == closeID
	tabHovered := c.Hovered() == id || closeHovered
	r := tg.rect

	c.HitWithOptions(id, vis, name, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	if active {
		activeBg := w.fade(gfx.RGB24(w.colors.Background))
		if w.isSettingsTab(tab) {
			// The settings page has no terminal below it, so its tab joins the
			// chrome background instead of painting a terminal-colored pill.
			activeBg = t.background
		}
		c.Rounded(r, 8, activeBg)
		c.Fill(gfx.Rect{X: r.X, Y: r.Y + 17, Width: r.Width, Height: 13}, activeBg)
	} else if tabHovered {
		c.Rounded(r, 6, t.hover)
	}
	if c.Clicked(id) {
		w.activateTab(tg.index)
		c.RequestFrame()
	}
	if ev, ok := c.PointerOn(id); ok && ev.Kind == gfx.PointerDown {
		switch ev.Button {
		case gfx.PointerButtonPrimary:
			w.beginTabDrag(tg.index, id, ev)
			c.Consume()
			c.RequestFrame()
		case gfx.PointerButtonMiddle:
			w.requestTab(tg.index)
			c.Consume()
			c.RequestFrame()
		case gfx.PointerButtonSecondary:
			w.openTabMenu(tg.index, ev.X, ev.Y)
			c.Consume()
			c.RequestFrame()
		}
	}

	if r.Width >= 20 {
		markRect := gfx.Rect{X: r.X + 9, Y: r.Y + 7, Width: 16, Height: 16}
		if w.isSettingsTab(tab) {
			bg := t.accent
			if !active {
				bg = bg.WithAlpha(.85)
			}
			c.Rounded(markRect, 5, bg)
			c.DrawIcon(icons.Settings3Line, gfx.Rect{X: markRect.X + 3, Y: markRect.Y + 3, Width: 10, Height: 10}, t.accentText)
		} else {
			alpha := float32(1)
			if !active {
				alpha = .85
			}
			drawMarkAlpha(c, markRect, tab.Icon, tab.Color, t, w.commandFor(tab.ProfileID), alpha)
		}
	}
	if r.Width > 68 {
		weight := float32(400)
		ink := t.muted
		if active {
			weight = 700
			if w.isSettingsTab(tab) {
				ink = t.text
			} else {
				ink = w.fade(gfx.RGB24(w.colors.Foreground))
			}
		}
		c.LabelOrEllipsis(name, gfx.Rect{X: r.X + 32, Y: r.Y, Width: r.Width - 68, Height: r.Height}, gfx.TextStyle{Size: 13, Weight: weight, Color: ink})
	}

	// The close button only shows for the active or hovered tab; its room
	// stays reserved by the name width so tabs never change width. On an
	// active tab its ink is the surface's foreground (terminal foreground or
	// theme text) and its hover background is 16% of that ink, as legacy
	// closeButton does; inactive hovered tabs keep the chrome text and hover.
	closeInk, closeHover := t.text, t.hover
	if active {
		closeInk = t.text
		if !w.isSettingsTab(tab) {
			closeInk = w.fade(gfx.RGB24(w.colors.Foreground))
		}
		closeHover = closeInk
		closeHover.Alpha *= .16
	}
	if r.Width >= 54 && (active || tabHovered) {
		if visClose := intersectRect(tg.close, g.viewport); visClose.Width > 0 {
			c.HitWithOptions(closeID, visClose, locales.CloseTab(), gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
			if closeHovered {
				c.Rounded(tg.close, 4, closeHover)
			}
			c.DrawIcon(icons.CloseLine, gfx.Rect{X: tg.close.X + 5, Y: tg.close.Y + 5, Width: 16, Height: 16}, closeInk)
			if c.Clicked(closeID) {
				w.requestTab(tg.index)
				c.RequestFrame()
			}
		}
	}
}

// stripIconButton draws one square button of the strip. The button stays a
// hit target at the ends of the scroll range so pressing it is harmless, but
// its icon fades to the muted color like the legacy stepButton.
func (w *Window) stripIconButton(c *gfx.Canvas, t chrome, id gfx.ID, r gfx.Rect, label string, ic gfx.Icon, ink gfx.Color) bool {
	c.HitWithOptions(id, r, label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	if c.Hovered() == id {
		c.Rounded(r, 6, t.hover)
	}
	c.DrawIcon(ic, gfx.Rect{X: r.X + (r.Width-16)/2, Y: r.Y + (r.Height-16)/2, Width: 16, Height: 16}, ink)
	return c.Clicked(id)
}

func (w *Window) drawStripControls(c *gfx.Canvas, t chrome, g *stripGeometry) {
	if g.scrollControls {
		leftInk, rightInk := t.text, t.text
		if w.tabStrip.scroll <= 0.01 {
			leftInk = t.muted.WithAlpha(.45)
		}
		if w.tabStrip.scroll >= g.maxScroll-0.01 {
			rightInk = t.muted.WithAlpha(.45)
		}
		if w.stripIconButton(c, t, controlID(304), g.leftArrow, locales.ScrollTabsLeft(), icons.ArrowLeftSLine, leftInk) {
			w.scrollTabs(-tabStep)
			c.RequestFrame()
		}
		if w.stripIconButton(c, t, controlID(305), g.rightArrow, locales.ScrollTabsRight(), icons.ArrowRightSLine, rightInk) {
			w.scrollTabs(tabStep)
			c.RequestFrame()
		}
		c.Fill(gfx.Rect{X: g.dividerAboveTabs, Y: 15, Width: 1, Height: 16}, t.line)
		if w.stripIconButton(c, t, controlID(303), g.allTabs, locales.AllTabs(), icons.ArrowDownSLine, t.text) {
			w.openTabsListAt(c.Focused())
			c.RequestFrame()
		}
	}

	// The divider belongs to the tab it separates from; it keeps its slot
	// even when hidden (beside the active last tab) so the buttons after the
	// tabs never move as the active tab changes.
	front := len(w.tabs.Tabs) > 0 && g.active == len(w.tabs.Tabs)-1
	if g.scrollControls || !front {
		c.Fill(gfx.Rect{X: g.dividerBelowTabs, Y: 15, Width: 1, Height: 16}, t.line)
	}
	if w.stripIconButton(c, t, gfx.Item(1), g.newTab, locales.NewTab(), icons.AddLine, t.text) {
		w.setError(w.openTab(w.defaultProfile))
		c.RequestFrame()
	}
	midline := g.newTab.Right() + stripButtonsGap + 4
	c.Fill(gfx.Rect{X: midline, Y: 15, Width: 1, Height: 16}, t.line)
	if w.stripIconButton(c, t, controlID(301), g.profiles, locales.Profiles(), icons.ArrowDownSLine, t.text) {
		w.dismiss()
		w.closeExclusive()
		w.clearHeldKeys()
		w.menu = true
		w.menuSerial++
		w.menuIndex = 0
		c.RequestFrame()
	}
	w.menuX = g.profiles.X
	if w.stripIconButton(c, t, controlID(300), g.settings, locales.Settings(), icons.Settings3Line, t.text) {
		w.preferences()
		c.RequestFrame()
	}
}
