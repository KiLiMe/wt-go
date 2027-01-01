package termview

import (
	"testing"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal/vt"
)

func TestRawKeyEventMapping(t *testing.T) {
	cases := []struct {
		name string
		in   gfx.KeyEvent
		want vt.KeyEvent
	}{
		{
			name: "plain letter",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Typed: "a"},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyA, Text: "a", Unshifted: 'a'},
		},
		{
			name: "shift letter",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierShift, Text: "a", Typed: "A"},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyA, Mods: vt.ModShift, Consumed: vt.ModShift, Text: "A", Unshifted: 'a'},
		},
		{
			name: "shift digit",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierShift, Text: "1", Typed: "!"},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyDigit1, Mods: vt.ModShift, Consumed: vt.ModShift, Text: "!", Unshifted: '1'},
		},
		{
			name: "ctrl chord",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierControl, Text: "c"},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyC, Mods: vt.ModCtrl, Unshifted: 'c'},
		},
		{
			name: "ctrl chord ignores typed",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierControl | gfx.ModifierShift, Text: "c", Typed: "C"},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyC, Mods: vt.ModCtrl | vt.ModShift, Unshifted: 'c'},
		},
		{
			name: "alt chord keeps base text",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierAlt, Text: "b"},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyB, Mods: vt.ModAlt, Text: "b", Unshifted: 'b'},
		},
		{
			name: "alt shift chord",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierAlt | gfx.ModifierShift, Text: "b", Typed: "B"},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyB, Mods: vt.ModAlt | vt.ModShift, Consumed: vt.ModAlt | vt.ModShift, Text: "B", Unshifted: 'b'},
		},
		{
			name: "altgr text is not ctrl alt",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierControl | gfx.ModifierAlt, Text: "2", Typed: "@", AltGr: true},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyDigit2, Text: "@", Unshifted: '2'},
		},
		{
			name: "altgr shift fourth level",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierControl | gfx.ModifierAlt | gfx.ModifierShift, Text: "2", Typed: "€", AltGr: true},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyDigit2, Mods: vt.ModShift, Consumed: vt.ModShift, Text: "€", Unshifted: '2'},
		},
		{
			name: "space",
			in:   gfx.KeyEvent{Key: gfx.KeySpace},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeySpace, Text: " ", Unshifted: ' '},
		},
		{
			name: "ctrl space",
			in:   gfx.KeyEvent{Key: gfx.KeySpace, Modifiers: gfx.ModifierControl},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeySpace, Mods: vt.ModCtrl, Unshifted: ' '},
		},
		{
			name: "release printable",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierShift, Text: "a", Release: true},
			want: vt.KeyEvent{Action: vt.KeyRelease, Key: vt.KeyA, Mods: vt.ModShift, Unshifted: 'a'},
		},
		{
			name: "release named",
			in:   gfx.KeyEvent{Key: gfx.KeyUp, Release: true},
			want: vt.KeyEvent{Action: vt.KeyRelease, Key: vt.KeyArrowUp},
		},
		{
			name: "modifier press",
			in:   gfx.KeyEvent{Key: gfx.KeyShiftLeft, Modifiers: gfx.ModifierShift},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyShiftLeft, Mods: vt.ModShift},
		},
		{
			name: "modifier release",
			in:   gfx.KeyEvent{Key: gfx.KeyShiftLeft, Release: true},
			want: vt.KeyEvent{Action: vt.KeyRelease, Key: vt.KeyShiftLeft},
		},
		{
			name: "caps lock",
			in:   gfx.KeyEvent{Key: gfx.KeyCapsLock},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyCapsLock},
		},
		{
			name: "repeat",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Typed: "a", Repeat: true},
			want: vt.KeyEvent{Action: vt.KeyRepeat, Key: vt.KeyA, Text: "a", Unshifted: 'a'},
		},
		{
			name: "unknown space",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Text: " ", Typed: " "},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeySpace, Text: " ", Unshifted: ' '},
		},
		{
			name: "punctuation",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Text: ";", Typed: ";"},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeySemicolon, Text: ";", Unshifted: ';'},
		},
		{
			name: "composed text",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "é", Typed: "é"},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyUnidentified, Text: "é", Unshifted: 'é'},
		},
		{
			name: "multi rune composed text",
			in:   gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "ab", Typed: "ab"},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyUnidentified, Text: "ab", Unshifted: 'a'},
		},
		{
			name: "f5",
			in:   gfx.KeyEvent{Key: gfx.KeyF5},
			want: vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyF1 + 4},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rawKeyEvent(tc.in); got != tc.want {
				t.Errorf("rawKeyEvent(%+v) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestKeyForRunePrintable(t *testing.T) {
	cases := map[rune]vt.Key{
		' ': vt.KeySpace, '`': vt.KeyBackquote, '-': vt.KeyMinus, '=': vt.KeyEqual,
		'[': vt.KeyBracketLeft, ']': vt.KeyBracketRight, '\\': vt.KeyBackslash,
		';': vt.KeySemicolon, '\'': vt.KeyQuote, ',': vt.KeyComma, '.': vt.KeyPeriod,
		'/': vt.KeySlash, 'A': vt.KeyA, 'z': vt.KeyZ, '0': vt.KeyDigit0, '9': vt.KeyDigit9,
	}
	for r, want := range cases {
		if got := keyForRune(r); got != want {
			t.Errorf("keyForRune(%q) = %v, want %v", r, got, want)
		}
	}
	if got := keyForRune('é'); got != vt.KeyUnidentified {
		t.Errorf("keyForRune(é) = %v, want unidentified", got)
	}
}

func TestWindowsAltGrDetection(t *testing.T) {
	const (
		rightAlt     = 0x0001
		leftAlt      = 0x0002
		rightControl = 0x0004
		leftControl  = 0x0008
	)
	cases := []struct {
		state uint16
		want  bool
	}{
		{0, false},
		{rightAlt | leftControl, true},
		{rightAlt | leftControl | 0x0010, true},
		{leftAlt | leftControl, false},
		{rightAlt | rightControl, false},
		{rightAlt | leftControl | rightControl, false},
	}
	for _, tc := range cases {
		event := gfx.KeyEvent{Win32: gfx.Win32Key{ControlState: tc.state}}
		if got := windowsAltGr(event); got != tc.want {
			t.Errorf("windowsAltGr(0x%04x) = %v, want %v", tc.state, got, tc.want)
		}
	}
}
