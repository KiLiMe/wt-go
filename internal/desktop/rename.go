package desktop

import (
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"

	"vivaterm/locales"
)

type renameState struct {
	tab    int
	editor *text.Editor
	bounds gfx.Rect
}

func renameID(name string) gfx.ID { return scopedID(renameScope, name) }

func (w *Window) beginRename(i int) {
	if i < 0 || i >= len(w.tabs.Tabs) {
		return
	}
	w.dismiss()
	w.closeExclusive()
	w.clearHeldKeys()
	w.renaming = &renameState{tab: i, editor: text.NewEditor(w.tabs.Tabs[i].Name)}
	w.inv.Invalidate()
}

func (w *Window) renameText() *app.TextInput {
	if w.renaming == nil {
		return nil
	}
	return &app.TextInput{Bounds: w.renaming.bounds, FontSize: 14, Editor: w.renaming.editor}
}

func (w *Window) commitRename() {
	r := w.renaming
	if r == nil {
		return
	}
	if r.tab >= 0 && r.tab < len(w.tabs.Tabs) {
		w.tabs.Tabs[r.tab].Name = strings.TrimSpace(r.editor.String())
	}
	w.renaming = nil
	w.focus = 0
	w.syncTitle()
	w.inv.Invalidate()
}

func (w *Window) cancelRename() {
	w.renaming = nil
	w.focus = 0
	w.inv.Invalidate()
}

func (w *Window) drawRename(c *gfx.Canvas, size gfx.Size) {
	r := w.renaming
	if r == nil {
		return
	}
	t := w.chrome()
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	screen := gfx.Rect{Width: size.Width, Height: size.Height}
	c.Fill(screen, gfx.RGBA(0, 0, 0, .56))
	c.HitWithOptions(renameID("backdrop"), screen, locales.RenameTab(), gfx.HitOptions{SkipFocus: true, Backdrop: true})
	if c.Clicked(renameID("backdrop")) {
		w.cancelRename()
		c.RequestFrame()
		return
	}
	width := min(size.Width-24, float32(320))
	height := float32(150)
	x, y := (size.Width-width)/2, (size.Height-height)/2
	box := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	c.HitWithOptions(renameID("card"), box, "", gfx.HitOptions{SkipFocus: true})
	c.Rounded(box, 10, t.card)
	c.RoundedBorder(box, 10, 1, t.border, t.card)
	c.Label(locales.RenameTab(), gfx.Rect{X: x + 20, Y: y + 16, Width: width - 40, Height: 24}, gfx.TextStyle{Size: 15, Weight: 600, Color: t.text})
	field := gfx.Rect{X: x + 20, Y: y + 50, Width: width - 40, Height: 34}
	r.bounds = gfx.Rect{X: field.X + 10, Y: field.Y + 6, Width: field.Width - 20, Height: 22}
	id := renameID("field")
	c.HitWithOptions(id, field, locales.RenameTab(), gfx.HitOptions{
		Role: gfx.RoleTextField, Cursor: gfx.PointerCursorText, Value: r.editor.String(),
		TextBounds: r.bounds, TextSize: 14, TextWeight: 400, TextColor: t.text, Autofocus: true,
	})
	c.RoundedBorder(field, 5, 1, t.border, t.background)
	if r.editor.RuneCount() == 0 {
		c.Label(locales.RenameTab(), gfx.Rect{X: field.X + 10, Y: field.Y + 6, Width: field.Width - 20, Height: 22}, gfx.TextStyle{Size: 14, Color: t.muted})
	}
	c.RequestFocusOnce(id)
	cancel := gfx.Rect{X: x + width - 212, Y: y + height - 46, Width: 92, Height: 32}
	ok := gfx.Rect{X: x + width - 112, Y: y + height - 46, Width: 92, Height: 32}
	if overlayButton(c, t, renameID("cancel"), cancel, locales.Cancel(), false, false) {
		w.cancelRename()
		c.RequestFrame()
		return
	}
	if overlayButton(c, t, renameID("ok"), ok, locales.Ok(), true, false) {
		w.commitRename()
		c.RequestFrame()
	}
}
