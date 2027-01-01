package terminal

import "vivaterm/internal/terminal/vt"

// controlKeys are the Control keys Ghostty's legacy encoding leaves to
// fixterms' CSI u, which it makes of a key's text only: these keys come
// without text, as Control keys do, and it sends nothing for them. xterm
// and most terminals send their C0 controls, which shells and editors
// read: Ctrl+I is Tab, Ctrl+M Enter and Ctrl+[ Esc.
var controlKeys = map[vt.Key]string{vt.KeyI: "\t", vt.KeyM: "\r", vt.KeyBracketLeft: "\x1b"}

// controlKey returns the C0 control of a Control key the encoder sent
// nothing for, as other Control keys send theirs (Ctrl+C is ^C). The
// Kitty keyboard protocol encodes these keys itself, so they never come
// here with it.
func controlKey(k vt.KeyEvent) []byte {
	c, ok := controlKeys[k.Key]
	if !ok || k.Action == vt.KeyRelease || k.Mods != vt.ModCtrl || k.Text != "" {
		return nil
	}
	return []byte(c)
}

// legacyKeys are how the keys the Kitty keyboard protocol turns into CSI u
// read to a program that never turned it on.
var legacyKeys = map[vt.Key]string{
	vt.KeyInsert:     "\x1b[2~",
	vt.KeyDelete:     "\x1b[3~",
	vt.KeyPageUp:     "\x1b[5~",
	vt.KeyPageDown:   "\x1b[6~",
	vt.KeyHome:       "\x1b[H",
	vt.KeyEnd:        "\x1b[F",
	vt.KeyArrowUp:    "\x1b[A",
	vt.KeyArrowDown:  "\x1b[B",
	vt.KeyArrowRight: "\x1b[C",
	vt.KeyArrowLeft:  "\x1b[D",
}

// legacyAppKeys are how Home, End and the arrows read when the program asked
// for DECCKM: ESC O instead of ESC [.
var legacyAppKeys = map[vt.Key]string{
	vt.KeyHome:       "\x1bOH",
	vt.KeyEnd:        "\x1bOF",
	vt.KeyArrowUp:    "\x1bOA",
	vt.KeyArrowDown:  "\x1bOB",
	vt.KeyArrowRight: "\x1bOC",
	vt.KeyArrowLeft:  "\x1bOD",
}

// legacyKey encodes a key the way a terminal did before the Kitty keyboard
// protocol, as xterm and a ConPTY read it. A ConPTY parses what the terminal
// writes into its input and keeps only what it can turn into keys: text, C0
// controls and CSI. The protocol's CSI u forms are not among those, so a
// program that turned the protocol on loses every key encoded that way, while
// the plain forms still arrive. Nil means the protocol's form stands.
func legacyKey(term *vt.Terminal, k vt.KeyEvent) []byte {
	if k.Action == vt.KeyRelease || k.Text != "" {
		return nil
	}
	if k.Mods == vt.ModShift && k.Key == vt.KeyTab {
		return []byte("\x1b[Z")
	}
	// Legacy terminals tell no Ctrl+Shift+letter from Ctrl+letter: both are the
	// C0 control.
	if k.Mods&^vt.ModShift == vt.ModCtrl && k.Key >= vt.KeyA && k.Key <= vt.KeyZ {
		return []byte{byte(k.Key-vt.KeyA) + 1}
	}
	if k.Mods != 0 {
		return nil
	}
	if term != nil && term.Mode(vt.ModeCursorKeys) {
		if s, ok := legacyAppKeys[k.Key]; ok {
			return []byte(s)
		}
	}
	if s, ok := legacyKeys[k.Key]; ok {
		return []byte(s)
	}
	return nil
}
