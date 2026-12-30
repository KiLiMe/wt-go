package desktop

import (
	"strings"

	"github.com/vivaui/viva/gfx"
)

// modalKeyID names a key a modal consumed: a named key, or a printable
// character when the key is KeyUnknown (which is how shortcut chords arrive).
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

// noteModalKey remembers a key whose press or repeat was consumed by a modal
// overlay or popup menu. Its repeats and release are then swallowed until the
// key is released, so a held Enter that closes one overlay cannot leak into
// the terminal or activate the next prompt.
func (w *Window) noteModalKey(e gfx.KeyEvent) {
	id, ok := modalKeyOf(e)
	if !ok {
		return
	}
	if w.modalKeys == nil {
		w.modalKeys = make(map[modalKeyID]struct{})
	}
	w.modalKeys[id] = struct{}{}
}

// modalSwallow reports whether e belongs to a key a modal consumed and must be
// ignored: repeats stay swallowed until release, and the release itself is
// swallowed and forgotten. A fresh non-repeat press clears any stale entry, as
// when a release never reached the window (a terminal that did not ask for key
// releases).
func (w *Window) modalSwallow(e gfx.KeyEvent) bool {
	if len(w.modalKeys) == 0 {
		return false
	}
	id, ok := modalKeyOf(e)
	if !ok {
		return false
	}
	if _, held := w.modalKeys[id]; !held {
		return false
	}
	if e.Release {
		delete(w.modalKeys, id)
		return true
	}
	if e.Repeat {
		return true
	}
	delete(w.modalKeys, id)
	return false
}

// modalPress records a key a modal is handling and reports whether the event
// is a repeat that the modal activation must ignore. Releases are not
// remembered; modalSwallow already handles the release of a remembered key.
func (w *Window) modalPress(e gfx.KeyEvent) bool {
	if e.Release {
		return false
	}
	w.noteModalKey(e)
	return e.Repeat
}
