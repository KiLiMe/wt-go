package desktop

import "testing"

func TestTerminalShortcutMapping(t *testing.T) {
	cases := []struct {
		goos, chord string
		want        terminalShortcut
	}{
		{"linux", "ctrl+shift+v", terminalShortcutPaste},
		{"linux", "shift+insert", terminalShortcutPaste},
		{"linux", "ctrl+insert", terminalShortcutCopy},
		{"linux", "ctrl+shift+a", terminalShortcutSelectAll},
		{"linux", "ctrl+shift+k", terminalShortcutClear},
		{"linux", "shift+pageup", terminalShortcutScrollPageUp},
		{"linux", "shift+pagedown", terminalShortcutScrollPageDown},
		{"linux", "shift+home", terminalShortcutScrollTop},
		{"linux", "shift+end", terminalShortcutScrollBottom},
		{"linux", "super+c", terminalShortcutNone},
		{"linux", "ctrl+shift+home", terminalShortcutNone},
		{"windows", "shift+pageup", terminalShortcutScrollPageUp},
		{"windows", "shift+home", terminalShortcutNone},
		{"windows", "ctrl+shift+home", terminalShortcutScrollTop},
		{"windows", "ctrl+shift+end", terminalShortcutScrollBottom},
		{"windows", "ctrl+shift+pageup", terminalShortcutScrollPageUp},
		{"darwin", "super+c", terminalShortcutCopy},
		{"darwin", "super+v", terminalShortcutPaste},
		{"darwin", "super+a", terminalShortcutSelectAll},
		{"darwin", "super+k", terminalShortcutClear},
		{"darwin", "super+pageup", terminalShortcutScrollPageUp},
		{"darwin", "super+home", terminalShortcutScrollTop},
		{"darwin", "super+end", terminalShortcutScrollBottom},
		{"linux", "ctrl+equal", terminalShortcutZoomIn},
		{"linux", "ctrl+shift+equal", terminalShortcutZoomIn},
		{"linux", "ctrl+minus", terminalShortcutZoomOut},
		{"linux", "ctrl+0", terminalShortcutZoomReset},
		{"windows", "ctrl+equal", terminalShortcutZoomIn},
		{"windows", "ctrl+shift+equal", terminalShortcutZoomIn},
		{"windows", "ctrl+minus", terminalShortcutZoomOut},
		{"windows", "ctrl+0", terminalShortcutZoomReset},
		{"darwin", "super+equal", terminalShortcutZoomIn},
		{"darwin", "shift+super+equal", terminalShortcutZoomIn},
		{"darwin", "super+shift+equal", terminalShortcutZoomIn},
		{"darwin", "super+minus", terminalShortcutZoomOut},
		{"darwin", "super+0", terminalShortcutZoomReset},
		{"darwin", "ctrl+equal", terminalShortcutNone},
		{"darwin", "shift+pageup", terminalShortcutScrollPageUp},
		{"darwin", "shift+home", terminalShortcutNone},
	}
	for _, tc := range cases {
		if got := terminalShortcutFor(tc.goos, tc.chord); got != tc.want {
			t.Errorf("terminalShortcutFor(%q, %q) = %v, want %v", tc.goos, tc.chord, got, tc.want)
		}
	}
}
