package desktop

import (
	"reflect"
	"strings"

	"github.com/vivaui/viva/gfx"
)

// modalKeyID names a key a modal consumed: a named key, or a printable
// character when the key is KeyUnknown (which is how shortcut chords and text
// input arrive).
type modalKeyID struct {
	key  gfx.Key
	text string
	mods gfx.Modifiers
}

func modalKeyOf(e gfx.KeyEvent) (modalKeyID, bool) {
	if e.Key != gfx.KeyUnknown {
		// Named keys keep their modifiers so plain Tab and Ctrl+Tab do not
		// collide: a global Ctrl+Tab repeat stays live after settings closes.
		mods := e.Modifiers & (gfx.ModifierControl | gfx.ModifierAlt | gfx.ModifierMeta | gfx.ModifierShift)
		return modalKeyID{key: e.Key, mods: mods}, true
	}
	text := strings.ToLower(e.Text)
	if len([]rune(text)) != 1 {
		return modalKeyID{}, false
	}
	// Shift is already reflected in the typed character; keeping it here would
	// miss the matching TextInsert (which carries no modifiers).
	mods := e.Modifiers & (gfx.ModifierControl | gfx.ModifierAlt | gfx.ModifierMeta)
	return modalKeyID{text: text, mods: mods}, true
}

// modalToken names the overlay or native text context that currently owns the
// keyboard. Any change (an overlay opening or closing, a question replaced by
// the next one, settings leaving or opening its popup) moves the keys the old
// context consumed into the swallow set.
type modalToken struct {
	renaming, about, question, pal, tabsList, winMenu, tabMenu, termMenu, prompt uintptr
	settings                                                                     bool
	prefs, popup                                                                 uintptr
	recording                                                                    string
	menu                                                                         bool
	menuSerial, questionSerial                                                   uint64
}

func pointerOf(v any) uintptr {
	if v == nil {
		return 0
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Ptr || rv.IsNil() {
		return 0
	}
	return rv.Pointer()
}

func (w *Window) modalTokenNow() modalToken {
	t := modalToken{
		renaming:       pointerOf(w.renaming),
		about:          pointerOf(w.about),
		question:       pointerOf(w.question),
		pal:            pointerOf(w.pal),
		tabsList:       pointerOf(w.tabsList),
		winMenu:        pointerOf(w.winMenu),
		tabMenu:        pointerOf(w.tabMenu),
		termMenu:       pointerOf(w.termMenu),
		prompt:         pointerOf(w.prompt),
		menu:           w.menu,
		menuSerial:     w.menuSerial,
		questionSerial: w.questionSerial,
	}
	if w.showingSettings() {
		t.settings = true
		t.prefs = pointerOf(w.prefs)
		if w.prefs != nil {
			t.popup = pointerOf(w.prefs.popup)
			t.recording = w.prefs.recording
		}
	}
	return t
}

// syncModalContext notices a keyboard-owner change and turns every key the old
// owner consumed into a key whose repeats/release must be swallowed. This is
// called from every keyboard and text dispatch entry, and from paint so a
// mouse click that closes an overlay settles the change before the next key.
func (w *Window) syncModalContext() {
	t := w.modalTokenNow()
	if t == w.modalOwner {
		return
	}
	if len(w.activeModalKeys) > 0 {
		if w.swallowModalKeys == nil {
			w.swallowModalKeys = make(map[modalKeyID]struct{})
		}
		if len(w.swallowModalKeys)+len(w.activeModalKeys) > 4096 {
			clear(w.swallowModalKeys)
		}
		for id := range w.activeModalKeys {
			w.swallowModalKeys[id] = struct{}{}
		}
		clear(w.activeModalKeys)
	}
	w.modalOwner = t
}

// active reports whether any real keyboard owner is present. Serial numbers
// distinguish two instances of the same overlay but stay non-zero after it
// closes, so comparing the whole token would make the empty state look busy.
func (t modalToken) active() bool {
	return t.renaming != 0 || t.about != 0 || t.question != 0 || t.pal != 0 ||
		t.tabsList != 0 || t.winMenu != 0 || t.tabMenu != 0 || t.termMenu != 0 || t.prompt != 0 ||
		t.settings || t.menu
}

func (w *Window) hasModalContext() bool {
	// Read the live fields: modalOwner may still name an overlay whose field
	// was cleared since the last sync, and serial numbers alone must not keep
	// the context active once every overlay closed.
	return w.modalTokenNow().active()
}

// modalConsumesAllKeys reports a context that owns every key it sees. The
// settings page without a popup or recording is narrower: it consumes named
// keys through preferencesKey and printable text through the native editor,
// while global shortcuts stay live and must not be marked as consumed.
func (w *Window) modalConsumesAllKeys() bool {
	if w.renaming != nil || w.about != nil || w.question != nil || w.pal != nil ||
		w.tabsList != nil || w.winMenu != nil || w.tabMenu != nil || w.termMenu != nil || w.menu || w.prompt != nil {
		return true
	}
	return w.showingSettings() && w.prefs != nil && (w.prefs.popup != nil || w.prefs.recording != "")
}

func (w *Window) addActiveKey(id modalKeyID) {
	if w.activeModalKeys == nil {
		w.activeModalKeys = make(map[modalKeyID]struct{})
	}
	// A long typing session is not a held key; keeping the table bounded is
	// enough because only the most recently held key can still repeat.
	if len(w.activeModalKeys) >= 1024 {
		clear(w.activeModalKeys)
	}
	w.activeModalKeys[id] = struct{}{}
}

// noteModalText records printable characters inserted through a native text
// editor while an overlay or the settings page owns the keyboard. The editor
// still handles repeats while that context stays open; once it closes these
// characters join the swallow set for held repeats.
func (w *Window) noteModalText(text string) {
	if !w.hasModalContext() {
		return
	}
	for _, r := range text {
		if r < 0x20 || r == 0x7f {
			continue
		}
		w.addActiveKey(modalKeyID{text: strings.ToLower(string(r))})
	}
}

// recordModalKeyEvent records a key consumed while a modal context owns the
// keyboard. Releases forget the key: a key already let go while the overlay
// was open must not be held against a later overlay.
func (w *Window) recordModalKeyEvent(e gfx.KeyEvent) {
	if !w.hasModalContext() {
		return
	}
	id, ok := modalKeyOf(e)
	if !ok {
		return
	}
	if e.Release {
		// A modifier may be released before the key itself; treat the release
		// as the same held key when its modifiers are a subset of the press.
		for stored := range w.activeModalKeys {
			if stored.key == id.key && stored.text == id.text && id.mods&^stored.mods == 0 {
				delete(w.activeModalKeys, stored)
			}
		}
		return
	}
	w.addActiveKey(id)
}

// modalSwallow reports whether e belongs to a key a closed modal consumed and
// must be ignored: repeats stay swallowed until release, and the release
// itself is swallowed and forgotten. A fresh non-repeat press clears any stale
// entry, as when a release never reached the window (a terminal that did not
// ask for key releases).
func (w *Window) modalSwallow(e gfx.KeyEvent) bool {
	if len(w.swallowModalKeys) == 0 {
		return false
	}
	id, ok := modalKeyOf(e)
	if !ok {
		return false
	}
	// The same physical key held while a modifier is released changes e's
	// modifiers but not its base key. Current modifiers being a subset of the
	// stored ones keeps that repeat swallowed; adding a modifier (plain Tab to
	// Ctrl+Tab) is not a subset and stays live for global shortcuts.
	matched := false
	for stored := range w.swallowModalKeys {
		if stored.key != id.key || stored.text != id.text {
			continue
		}
		if id.mods&^stored.mods != 0 {
			continue
		}
		matched = true
		if e.Release || !e.Repeat {
			delete(w.swallowModalKeys, stored)
		}
	}
	if !matched {
		return false
	}
	return e.Release || e.Repeat
}
