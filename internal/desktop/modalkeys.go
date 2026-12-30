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
}

func modalKeyOf(e gfx.KeyEvent) (modalKeyID, bool) {
	if e.Key != gfx.KeyUnknown {
		return modalKeyID{key: e.Key}, true
	}
	text := strings.ToLower(e.Text)
	if len([]rune(text)) != 1 {
		return modalKeyID{}, false
	}
	return modalKeyID{text: text}, true
}

// modalToken names the overlay or native text context that currently owns the
// keyboard. Any change (an overlay opening or closing, a question replaced by
// the next one, settings leaving or opening its popup) moves the keys the old
// context consumed into the swallow set.
type modalToken struct {
	renaming, about, question, pal, tabMenu, termMenu, prompt uintptr
	settings                                                  bool
	prefs, popup                                              uintptr
	recording                                                 string
	menu                                                      bool
	menuSerial, questionSerial                                uint64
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

func (w *Window) hasModalContext() bool { return w.modalOwner != (modalToken{}) }

// modalConsumesAllKeys reports a context that owns every key it sees. The
// settings page without a popup or recording is narrower: it consumes named
// keys through preferencesKey and printable text through the native editor,
// while global shortcuts stay live and must not be marked as consumed.
func (w *Window) modalConsumesAllKeys() bool {
	if w.renaming != nil || w.about != nil || w.question != nil || w.pal != nil ||
		w.tabMenu != nil || w.termMenu != nil || w.menu || w.prompt != nil {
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
		delete(w.activeModalKeys, id)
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
	if _, held := w.swallowModalKeys[id]; !held {
		return false
	}
	if e.Release {
		delete(w.swallowModalKeys, id)
		return true
	}
	if e.Repeat {
		return true
	}
	delete(w.swallowModalKeys, id)
	return false
}
