//go:build linux || darwin

package desktop

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/action"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

var tabsListTestNames = []string{
	"Alpha", "Alphabet", "Bash Ubuntu", "Beta", "Build Tool", "Cargo", "Delta", "Docker",
	"Echo", "Editor", "Files", "Gamma", "Git", "Gradle", "History", "Iota", "Java",
	"Kilo", "Lima", "Mike", "November", "Omega",
}

func openTabsListOverflow(t *testing.T, withSettings bool) (*Window, *headless.Session) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "PowerShell 7"
	addDummyTabs(w, tabsListTestNames...)
	if withSettings {
		if !w.dispatch(action.Settings, false) {
			t.Fatal("settings did not open")
		}
	}
	s.Frame()
	if !w.stripGeom.scrolls {
		t.Fatal("fixture did not overflow")
	}
	return w, s
}

func openTabsListOverlay(t *testing.T, w *Window, s *headless.Session) {
	t.Helper()
	n, ok := findNode(s, locales.AllTabs(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("All tabs button not found")
	}
	clickNode(t, s, n)
	if w.tabsList == nil {
		t.Fatal("All tabs button did not open the list")
	}
}

func rowNodes(s *headless.Session) []string {
	var out []string
	for _, n := range s.Access() {
		if n.Role == gfx.RoleMenuItem {
			out = append(out, n.Label)
		}
	}
	return out
}

func TestMatchTabs(t *testing.T) {
	names := []string{"PowerShell 7", "pwsh Dev", "Bash Ubuntu", "Alphabet", "Alpha"}
	cases := []struct {
		filter string
		want   []int
	}{
		{"", []int{0, 1, 2, 3, 4}},
		{"   ", []int{0, 1, 2, 3, 4}},
		{"p7", []int{0}},
		{"ps7", []int{0}},
		{"ubuntu", []int{2}},
		{"AL", []int{4, 3}},
		{"zzz", nil},
	}
	for _, tc := range cases {
		got := matchTabs(tc.filter, names)
		if len(got) != len(tc.want) {
			t.Errorf("matchTabs(%q) = %v, want %v", tc.filter, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("matchTabs(%q) = %v, want %v", tc.filter, got, tc.want)
				break
			}
		}
	}
	// Equal scores keep their original order.
	if got := matchTabs("a", []string{"ab", "ab"}); len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Errorf("stable tie = %v", got)
	}
}

func TestTabsListOverflowEntryFilterAndSettings(t *testing.T) {
	w, s := openTabsListOverflow(t, true)
	if !w.showingSettings() || w.settingsTab == nil {
		t.Fatal("settings tab not active")
	}
	openTabsListOverlay(t, w, s)
	l := w.tabsList
	if l == nil {
		t.Fatal("list did not open")
	}
	hits := w.tabsListMatched(l)
	if len(hits) != len(w.tabs.Tabs) {
		t.Fatalf("empty filter listed %d of %d tabs", len(hits), len(w.tabs.Tabs))
	}
	settingsAt := w.tabs.Index(w.settingsTab)
	foundSettings := false
	for _, hit := range hits {
		if hit == settingsAt {
			foundSettings = true
		}
	}
	if !foundSettings {
		t.Fatal("all-tabs list omitted the settings tab")
	}

	if err := s.Type("alp"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	hits = w.tabsListMatched(l)
	if len(hits) != 2 {
		t.Fatalf("filter alp matched %v", hits)
	}
	rows := rowNodes(s)
	if len(rows) != 2 || rows[0] != "Alpha" || rows[1] != "Alphabet" {
		t.Fatalf("filter alp rows = %v", rows)
	}
	for i := 0; i < 3; i++ {
		if err := s.Keys("backspace"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Type("zzz"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if len(w.tabsListMatched(l)) != 0 {
		t.Fatalf("zzz matched %v", w.tabsListMatched(l))
	}
	if !s.HasText(locales.TabListNoMatch()) {
		t.Fatalf("no-match text missing: %v", s.Texts())
	}
	if rows := rowNodes(s); len(rows) != 0 {
		t.Fatalf("no-match rows = %v", rows)
	}
	for i := 0; i < 3; i++ {
		if err := s.Keys("backspace"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabsList != nil {
		t.Fatal("Esc did not close the list")
	}
}

func TestTabsListNavigationRevealAndActivate(t *testing.T) {
	w, s := openTabsListOverflow(t, false)
	realView := w.active()
	openTabsListOverlay(t, w, s)
	l := w.tabsList
	if l == nil {
		t.Fatal("list did not open")
	}
	for i := 0; i < 9; i++ {
		if err := s.Keys("down"); err != nil {
			t.Fatal(err)
		}
	}
	s.Frame()
	if l.selected != 9 {
		t.Fatalf("Down x9 selected = %d", l.selected)
	}
	if err := s.Keys("ctrl+n"); err != nil {
		t.Fatal(err)
	}
	if l.selected != 10 {
		t.Fatalf("Ctrl+N selected = %d", l.selected)
	}
	if err := s.Keys("ctrl+p"); err != nil {
		t.Fatal(err)
	}
	if l.selected != 9 {
		t.Fatalf("Ctrl+P selected = %d", l.selected)
	}
	if res := w.key(gfx.KeyEvent{Key: gfx.KeyUp, Repeat: true}); !res.Handled || l.selected != 8 {
		t.Fatalf("Up repeat selected = %d res=%+v", l.selected, res)
	}
	if res := w.shortcutKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "n", Modifiers: gfx.ModifierControl, Repeat: true}); !res.Handled || l.selected != 9 {
		t.Fatalf("Ctrl+N repeat selected = %d res=%+v", l.selected, res)
	}
	if res := w.shortcutKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "p", Modifiers: gfx.ModifierControl, Repeat: true}); !res.Handled || l.selected != 8 {
		t.Fatalf("Ctrl+P repeat selected = %d res=%+v", l.selected, res)
	}
	// Activation keys ignore repeats.
	beforeActive := w.tabs.Active
	if res := w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true}); !res.Handled {
		t.Fatal("Enter repeat was not consumed")
	}
	if w.tabsList == nil || w.tabs.Active != beforeActive {
		t.Fatalf("Enter repeat closed/activated: list=%v active=%d", w.tabsList != nil, w.tabs.Active)
	}
	if res := w.key(gfx.KeyEvent{Key: gfx.KeyEscape, Repeat: true}); !res.Handled {
		t.Fatal("Escape repeat was not consumed")
	}
	if w.tabsList == nil {
		t.Fatal("Escape repeat closed the list")
	}

	// Moving to the last row scrolls the list so the selected row is drawn.
	w.tabsListMove(100)
	s.Frame()
	if l.selected != len(w.tabs.Tabs)-1 || l.scroll <= 0 {
		t.Fatalf("last row selected=%d scroll=%v", l.selected, l.scroll)
	}
	lastName := w.tabName(w.tabs.Tabs[len(w.tabs.Tabs)-1])
	n, ok := findNode(s, lastName, gfx.RoleMenuItem, 0)
	if !ok {
		t.Fatalf("selected last row %q not drawn after reveal", lastName)
	}
	if n.Bounds.Y < l.list.Y-1 || n.Bounds.Y+n.Bounds.Height > l.list.Y+l.list.Height+1 {
		t.Fatalf("selected row bounds %+v outside list %+v", n.Bounds, l.list)
	}
	// The wheel scrolls the list itself without losing the selected row.
	beforeScroll := l.scroll
	if err := s.Scroll(gfx.ScrollEvent{X: l.list.X + l.list.Width/2, Y: l.list.Y + l.list.Height/2, DeltaY: -60}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if l.scroll >= beforeScroll {
		t.Fatalf("list wheel did not scroll up: %v -> %v", beforeScroll, l.scroll)
	}

	// Filter to the real terminal tab and Enter; focus returns to its pane.
	if err := s.Type("power"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if hits := w.tabsListMatched(l); len(hits) != 1 || hits[0] != 0 {
		t.Fatalf("power matched %v", hits)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabsList != nil || w.tabs.Active != 0 {
		t.Fatalf("Enter list=%v active=%d", w.tabsList != nil, w.tabs.Active)
	}
	// The same held Enter that closed the list is swallowed until a fresh
	// press, so it does not submit a line in the terminal.
	if res := w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true}); !res.Handled {
		t.Fatal("Enter repeat was not swallowed after the list closed")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus was not restored after Enter selection")
	}
	if err := s.Type("ok"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(realView.Session.Contents(), "got=ok") }) {
		t.Fatalf("input after list selection: %q", realView.Session.Contents())
	}
}

func TestTabsListMouseSelectionBackdropAndFocus(t *testing.T) {
	w, s := openTabsListOverflow(t, false)
	realView := w.active()
	openTabsListOverlay(t, w, s)
	// Click the real tab's row.
	n, ok := findNode(s, "PowerShell 7", gfx.RoleMenuItem, 0)
	if !ok {
		t.Fatalf("real tab row missing: %v", rowNodes(s))
	}
	clickNode(t, s, n)
	if w.tabsList != nil || w.tabs.Active != 0 {
		t.Fatalf("row click list=%v active=%d", w.tabsList != nil, w.tabs.Active)
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus not restored after row click")
	}
	if err := s.Type("hi"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(realView.Session.Contents(), "got=hi") }) {
		t.Fatalf("input after row click: %q", realView.Session.Contents())
	}

	// Backdrop click closes and restores focus.
	openTabsListOverlay(t, w, s)
	bounds := w.tabsList.bounds
	if err := s.Click(5, bounds.Y+20); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabsList != nil {
		t.Fatal("backdrop did not close the list")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus not restored after backdrop close")
	}
	if err := s.Type("yo"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(realView.Session.Contents(), "got=yo") }) {
		t.Fatalf("input after backdrop close: %q", realView.Session.Contents())
	}
}

func TestTabsListClosesOtherOverlays(t *testing.T) {
	w, s := openTabsListOverflow(t, false)
	w.openPalette()
	s.Frame()
	if w.pal == nil {
		t.Fatal("palette did not open")
	}
	w.openTabsList()
	s.Frame()
	if w.pal != nil || w.tabsList == nil {
		t.Fatalf("openTabsList pal=%v list=%v", w.pal != nil, w.tabsList != nil)
	}
	w.openTabsList() // idempotent reopen
	s.Frame()
	if w.tabsList == nil {
		t.Fatal("reopen left list nil")
	}
}

func TestTabsListLongNameWraps(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "PowerShell 7"
	addDummyTabs(w, tabsListTestNames...)
	longName := "Long " + strings.Repeat("segment ", 20) + "TAILMARK"
	addDummyTabs(w, longName)
	s.Frame()
	openTabsListOverlay(t, w, s)
	if err := s.Type("tailmark"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if hits := w.tabsListMatched(w.tabsList); len(hits) != 1 {
		t.Fatalf("tailmark matched %v", hits)
	}
	n, ok := findNode(s, longName, gfx.RoleMenuItem, 0)
	if !ok {
		t.Fatalf("long-name row missing: %v", rowNodes(s))
	}
	if n.Bounds.Height <= tabsListRowStep {
		t.Fatalf("long-name row height = %v, want wrapped over %v", n.Bounds.Height, tabsListRowStep)
	}
}

func TestTabsListModalRepeatSwallow(t *testing.T) {
	f := openRepeatFixture(t)
	// Overflow the strip so the All tabs entry appears while the raw-reading
	// terminal stays the active tab.
	addDummyTabs(f.w, tabsListTestNames...)
	f.s.Frame()
	if !f.w.stripGeom.scrolls {
		t.Fatal("fixture did not overflow")
	}
	openTabsListOverlay(t, f.w, f.s)
	if f.w.tabsList == nil {
		t.Fatal("list did not open")
	}
	// shortcutKey leaves printable keys to the filter editor, so sendKey
	// returns false after inserting.
	if f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}) {
		t.Fatal("printable filter key was handled by the shortcut layer")
	}
	if f.w.tabsList == nil || f.w.tabsList.editor.String() != "a" {
		t.Fatalf("filter = %+v", f.w.tabsList)
	}
	// Close by clicking outside the card; the held 'a' repeat must be
	// swallowed until a fresh press (no release is sent).
	bounds := f.w.tabsList.bounds
	if err := f.s.Click(5, bounds.Y+20); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if f.w.tabsList != nil {
		t.Fatal("backdrop does not close list")
	}
	if !pumpUntil(t, f.s, func() bool { return terminalFocused(f.s) }) {
		t.Fatal("terminal focus not restored after list close")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: true}) {
		t.Fatal("repeat a was not swallowed after list closed")
	}
	f.noLeak()
	if f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}) {
		t.Fatal("fresh a was still swallowed")
	}
	f.waitLeak("a")
}
