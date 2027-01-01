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
	return &app.TextInput{Bounds: v.cursor, CopyOverride: true, CopyText: v.Session.Selection, FontSize: v.EffectiveFontSize(), MonoFace: v.Face, AltSendsEscape: true, KeyReleases: true, OnEvent: func(e app.TextEvent) (app.TextState, error) {
		if e.Kind == app.TextInsert || e.Kind == app.TextPaste {
			v.blinkFocused = false // typing shows the cursor again
			return app.TextState{}, v.Session.Text(e.Text, e.Kind == app.TextPaste)
		}
		return app.TextState{}, nil
	}}
}

var keys = map[gfx.Key]vt.Key{
	gfx.KeyTab:          vt.KeyTab,
	gfx.KeyEnter:        vt.KeyEnter,
	gfx.KeySpace:        vt.KeySpace,
	gfx.KeyEscape:       vt.KeyEscape,
	gfx.KeyLeft:         vt.KeyArrowLeft,
	gfx.KeyRight:        vt.KeyArrowRight,
	gfx.KeyUp:           vt.KeyArrowUp,
	gfx.KeyDown:         vt.KeyArrowDown,
	gfx.KeyHome:         vt.KeyHome,
	gfx.KeyEnd:          vt.KeyEnd,
	gfx.KeyBackspace:    vt.KeyBackspace,
	gfx.KeyDelete:       vt.KeyDelete,
	gfx.KeyInsert:       vt.KeyInsert,
	gfx.KeyPageUp:       vt.KeyPageUp,
	gfx.KeyPageDown:     vt.KeyPageDown,
	gfx.KeyCapsLock:     vt.KeyCapsLock,
	gfx.KeyShiftLeft:    vt.KeyShiftLeft,
	gfx.KeyShiftRight:   vt.KeyShiftRight,
	gfx.KeyControlLeft:  vt.KeyControlLeft,
	gfx.KeyControlRight: vt.KeyControlRight,
	gfx.KeyAltLeft:      vt.KeyAltLeft,
	gfx.KeyAltRight:     vt.KeyAltRight,
	gfx.KeyMetaLeft:     vt.KeyMetaLeft,
	gfx.KeyMetaRight:    vt.KeyMetaRight,
}

// keyPress identifies a key down so its release can be matched with it. Viva
// returns the press's Key and Text on its release even after modifiers change.
type keyPress struct {
	key  gfx.Key
	text string
}

func keyPressOf(e gfx.KeyEvent) keyPress { return keyPress{key: e.Key, text: e.Text} }

// rawKeyEvent translates Viva's raw keyboard event into the event Ghostty's
// key encoder takes. A release carries only the key's identity: typing must
// not be replayed on key up. Consumed records modifiers that made the typed
// character, as Shift does for "A" from "a".
func rawKeyEvent(e gfx.KeyEvent) vt.KeyEvent {
	k := vt.KeyEvent{Key: keys[e.Key], Action: vt.KeyPress}
	if e.Release {
		k.Action = vt.KeyRelease
	} else if e.Repeat {
		k.Action = vt.KeyRepeat
	}
	if e.Key >= gfx.KeyF1 && e.Key <= gfx.KeyF12 {
		k.Key = vt.KeyF1 + vt.Key(e.Key-gfx.KeyF1)
	}
	base := rune(0)
	if e.Text != "" {
		base, _ = utf8.DecodeRuneInString(e.Text)
	}
	if base == 0 && e.Key == gfx.KeySpace {
		base = ' '
	}
	if base != 0 {
		k.Unshifted = base
		if e.Key == gfx.KeyUnknown && utf8.RuneCountInString(e.Text) == 1 {
			if key := keyForRune(base); key != vt.KeyUnidentified {
				k.Key = key
			}
		}
	}
	k.Mods = modifiers(e.Modifiers)
	if e.Release {
		return k
	}
	typed := e.Typed
	if e.AltGr && typed != "" {
		// AltGr is a layout level, not a Ctrl+Alt chord; its resolved text
		// must reach the encoder as typing.
		k.Mods &^= vt.ModCtrl | vt.ModAlt
	}
	if typed != "" {
		k.Text = typed
	} else {
		k.Text = e.Text
		if e.Key == gfx.KeySpace && k.Mods&(vt.ModCtrl|vt.ModSuper) == 0 {
			k.Text = " "
		}
	}
	if k.Mods&vt.ModCtrl != 0 {
		k.Text = ""
	}
	if k.Text != "" && base != 0 {
		if first, _ := utf8.DecodeRuneInString(k.Text); first != base {
			k.Consumed = k.Mods & (vt.ModShift | vt.ModAlt)
		}
	}
	return k
}

func keyForRune(r rune) vt.Key {
	switch {
	case r == ' ':
		return vt.KeySpace
	case r == '`':
		return vt.KeyBackquote
	case r == '-':
		return vt.KeyMinus
	case r == '=':
		return vt.KeyEqual
	case r == '[':
		return vt.KeyBracketLeft
	case r == ']':
		return vt.KeyBracketRight
	case r == '\\':
		return vt.KeyBackslash
	case r == ';':
		return vt.KeySemicolon
	case r == '\'':
		return vt.KeyQuote
	case r == ',':
		return vt.KeyComma
	case r == '.':
		return vt.KeyPeriod
	case r == '/':
		return vt.KeySlash
	case r >= 'a' && r <= 'z':
		return vt.KeyA + vt.Key(r-'a')
	case r >= 'A' && r <= 'Z':
		return vt.KeyA + vt.Key(r-'A')
	case r >= '0' && r <= '9':
		return vt.KeyDigit0 + vt.Key(r-'0')
	}
	return vt.KeyUnidentified
}

// windowsAltGr reports Windows' Ctrl+Alt presentation of AltGr from the
// console key record. Viva delivers the rendered character as a separate
// text event on Windows, so the raw key must not also be encoded as a chord.
func windowsAltGr(e gfx.KeyEvent) bool {
	const rightAlt, rightControl, leftControl = 0x0001, 0x0004, 0x0008
	state := e.Win32.ControlState
	return state&rightAlt != 0 && state&leftControl != 0 && state&rightControl == 0
}

// ForgetKeys drops presses tracked for release pairing when the terminal
// loses the keyboard context. Viva releases held keys for the old target
// itself; any release arriving after the context change must not become an
// orphan sequence.
func (v *View) ForgetKeys() { v.keysDown = nil }

func (v *View) markKeyDown(id keyPress) {
	if v.keysDown == nil {
		v.keysDown = make(map[keyPress]int)
	}
	v.keysDown[id]++
}

func (v *View) keyIsDown(id keyPress) bool { return v.keysDown[id] > 0 }

func (v *View) markKeyUp(id keyPress) bool {
	n := v.keysDown[id]
	if n <= 0 {
		return false
	}
	if n == 1 {
		delete(v.keysDown, id)
	} else {
		v.keysDown[id] = n - 1
	}
	return true
}

func (v *View) Key(e gfx.KeyEvent) gfx.EventResult {
	if v.Session.Ended() {
		return gfx.EventResult{}
	}
	if !e.Release {
		v.blinkFocused = false // a key shows the cursor on the next frame
	}
	if windowsAltGr(e) {
		return gfx.EventResult{Handled: true}
	}
	k := rawKeyEvent(e)
	id := keyPressOf(e)
	if e.Release {
		if !v.markKeyUp(id) {
			return gfx.EventResult{Handled: true}
		}
		v.err = v.Session.Key(k)
		return gfx.EventResult{Handled: true}
	}
	if k.Mods == vt.ModCtrl|vt.ModShift && k.Key == vt.KeyC {
		return gfx.EventResult{Handled: true, ClipboardText: v.Session.Selection()}
	}
	if e.Repeat {
		if !v.keyIsDown(id) {
			return gfx.EventResult{Handled: true}
		}
	} else {
		v.markKeyDown(id)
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
		v.hoverSegments = nil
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
		v.hoverSegments = nil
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
	v.hoverSegments = nil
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
	v.hoverSegments = nil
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
