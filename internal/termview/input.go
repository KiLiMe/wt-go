package termview

import (
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal/vt"
)

func (v *View) Text(app.TextInputContext) *app.TextInput {
	if v.Session.Ended() {
		return nil
	}
	return &app.TextInput{Bounds: v.cursor, CopyOverride: true, CopyText: v.Session.Selection, FontSize: v.FontSize, AltSendsEscape: true, OnEvent: func(e app.TextEvent) (app.TextState, error) {
		if e.Kind == app.TextInsert || e.Kind == app.TextPaste {
			v.blinkFocused = false // typing shows the cursor again
			return app.TextState{}, v.Session.Text(e.Text, e.Kind == app.TextPaste)
		}
		return app.TextState{}, nil
	}}
}

var keys = map[gfx.Key]vt.Key{
	gfx.KeyTab:       vt.KeyTab,
	gfx.KeyEnter:     vt.KeyEnter,
	gfx.KeySpace:     vt.KeySpace,
	gfx.KeyEscape:    vt.KeyEscape,
	gfx.KeyLeft:      vt.KeyArrowLeft,
	gfx.KeyRight:     vt.KeyArrowRight,
	gfx.KeyUp:        vt.KeyArrowUp,
	gfx.KeyDown:      vt.KeyArrowDown,
	gfx.KeyHome:      vt.KeyHome,
	gfx.KeyEnd:       vt.KeyEnd,
	gfx.KeyBackspace: vt.KeyBackspace,
	gfx.KeyDelete:    vt.KeyDelete,
	gfx.KeyInsert:    vt.KeyInsert,
	gfx.KeyPageUp:    vt.KeyPageUp,
	gfx.KeyPageDown:  vt.KeyPageDown,
}

func (v *View) Key(e gfx.KeyEvent) gfx.EventResult {
	if v.Session.Ended() {
		return gfx.EventResult{}
	}
	if !e.Release {
		v.blinkFocused = false // a key shows the cursor on the next frame
	}
	k := vt.KeyEvent{Key: keys[e.Key], Action: vt.KeyPress, Text: e.Text}
	if e.Release {
		k.Action = vt.KeyRelease
	} else if e.Repeat {
		k.Action = vt.KeyRepeat
	}
	if e.Key >= gfx.KeyF1 && e.Key <= gfx.KeyF12 {
		k.Key = vt.KeyF1 + vt.Key(e.Key-gfx.KeyF1)
	}
	if e.Text != "" {
		r, _ := utf8.DecodeRuneInString(e.Text)
		k.Unshifted = r
		if e.Modifiers&gfx.ModifierControl != 0 {
			k.Text = ""
		}
		switch {
		case r == '[':
			k.Key = vt.KeyBracketLeft
		case r == ']':
			k.Key = vt.KeyBracketRight
		case r >= 'a' && r <= 'z':
			k.Key = vt.KeyA + vt.Key(r-'a')
		case r >= '0' && r <= '9':
			k.Key = vt.KeyDigit0 + vt.Key(r-'0')
		}
	}
	k.Mods = modifiers(e.Modifiers)
	if k.Mods == vt.ModCtrl|vt.ModShift && k.Key == vt.KeyC {
		return gfx.EventResult{Handled: true, ClipboardText: v.Session.Selection()}
	}
	v.err = v.Session.Key(k)
	return gfx.EventResult{Handled: true, Repaint: true}
}

func modifiers(m gfx.Modifiers) (mods vt.Mods) {
	if m&gfx.ModifierShift != 0 {
		mods |= vt.ModShift
	}
	if m&gfx.ModifierControl != 0 {
		mods |= vt.ModCtrl
	}
	if m&gfx.ModifierAlt != 0 {
		mods |= vt.ModAlt
	}
	if m&gfx.ModifierMeta != 0 {
		mods |= vt.ModSuper
	}
	return mods
}

// Pointer routes one pointer event to the view. It reports true when the
// scrollbar consumed the event, so a caller can consume the Viva pointer pass
// and keep the event from becoming a click.
func (v *View) Pointer(e gfx.PointerEvent) bool {
	v.pointerX, v.pointerY = e.X, e.Y
	v.pointerMods = e.Modifiers
	if e.Kind == gfx.PointerExit {
		v.CancelPointer()
		return false
	}
	v.pointerIn = true
	if e.Kind == gfx.PointerDown {
		v.barSwallowRelease = false
	}
	if v.scrollbarPointer(e) {
		v.hoverActive = false
		v.pressed = false
		return true
	}
	switch e.Kind {
	case gfx.PointerDown:
		if e.Button == gfx.PointerButtonPrimary {
			v.pressed, v.moved = true, false
			v.pressX, v.pressY = e.X, e.Y
		}
	case gfx.PointerMove:
		if v.pressed && abs32(e.X-v.pressX)+abs32(e.Y-v.pressY) > 4 {
			v.moved = true
		}
	case gfx.PointerUp:
		if e.Button == gfx.PointerButtonPrimary && v.pressed && !v.moved && v.Links.Open && !v.overScrollbar(e.X, e.Y) {
			if hit := v.mouseLink(e.X, e.Y, e.Modifiers); hit.ok && v.OnOpenLink != nil {
				v.OnOpenLink(hit.kind, hit.text, v.directory())
			}
		}
		if e.Button == gfx.PointerButtonPrimary {
			v.pressed = false
		}
	}
	var action vt.MouseAction
	switch e.Kind {
	case gfx.PointerDown:
		action = vt.MousePress
	case gfx.PointerMove:
		action = vt.MouseMotion
	case gfx.PointerUp:
		action = vt.MouseRelease
	default:
		return false
	}
	button := vt.ButtonNone
	switch e.Button {
	case gfx.PointerButtonPrimary:
		button = vt.ButtonLeft
	case gfx.PointerButtonSecondary:
		button = vt.ButtonRight
	case gfx.PointerButtonMiddle:
		button = vt.ButtonMiddle
	}
	s := v.renderScale()
	v.err = v.Session.Pointer(action, button, modifiers(e.Modifiers), (e.X-v.bounds.X)*s, (e.Y-v.bounds.Y)*s)
	v.syncAutoscroll()
	return false
}

// HoverPointer records pointer hover coordinates reported by the window's
// global pointer hook without sending a pointer event to the program. The next
// paint updates link hover, scrollbar hover and the pointer shape.
func (v *View) HoverPointer(e gfx.PointerEvent) {
	v.pointerX, v.pointerY = e.X, e.Y
	v.pointerMods = e.Modifiers
	if e.Kind == gfx.PointerExit {
		v.pointerIn = false
		v.hoverActive = false
		v.barHover = false
		return
	}
	v.pointerIn = true
	v.barHover = v.overScrollbar(e.X, e.Y)
}

// CancelPointer ends scrollbar dragging, selection autoscroll and the current
// pointer gesture without touching the selection the user already made.
func (v *View) CancelPointer() {
	v.cancelScrollbarDrag()
	v.stopAutoscroll()
	v.pressed, v.moved = false, false
	v.pointerIn = false
	v.hoverActive = false
	if v.Session != nil {
		v.Session.CancelPointer()
	}
}

// ClearHover drops hover-only pointer state, reporting whether anything
// changed. It is used when the pointer moves off the terminal without a press.
func (v *View) ClearHover() bool {
	changed := v.pointerIn || v.hoverActive || v.barHover
	v.pointerIn = false
	v.hoverActive = false
	v.barHover = false
	return changed
}

// ScrollbarHeld reports whether the primary button is dragging the scrollbar.
func (v *View) ScrollbarHeld() bool { return v.barHeld }

// CancelScrollbarDrag ends a scrollbar drag without touching a selection drag.
func (v *View) CancelScrollbarDrag() { v.cancelScrollbarDrag() }

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// SelectionText is the text currently selected in this pane.
func (v *View) SelectionText() string { return v.Session.Selection() }
