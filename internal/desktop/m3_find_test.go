//go:build linux || darwin

package desktop

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/action"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

func TestFindBarFollowsFocusedPaneAndClosesOnSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'needle one\\r\\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "needle one") }) {
		t.Fatalf("left output = %q", view.Session.Contents())
	}
	if err := s.Keys("alt+shift+right"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	right := w.active()
	if right == view {
		t.Fatal("split did not create and focus a second pane")
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(right.Session.Contents(), "needle one") }) {
		t.Fatalf("right output = %q", right.Session.Contents())
	}
	// Focus the left pane and open find there.
	if err := s.Keys("alt+left"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.active() != view {
		t.Fatal("left pane did not regain focus")
	}
	if err := s.Keys("ctrl+shift+f"); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("needle"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prompt == nil || w.prompt.query != "needle" || w.prompt.session != view.Session {
		t.Fatalf("prompt = %+v", w.prompt)
	}
	if st := view.Session.SearchStatus(); st.Total == 0 {
		t.Fatalf("left search status = %+v", st)
	}
	if !pumpUntil(t, s, func() bool { return view.Session.SearchStatus().Selected > 0 }) {
		t.Fatalf("left search never selected a match: %+v", view.Session.SearchStatus())
	}

	// Clicking the right pane moves focus there and follows the bar with the
	// same query: the old pane's search ends and the new pane gets it.
	tab := w.tabs.Tabs[w.tabs.Active]
	for _, place := range tab.Layout(w.room).Panes {
		if w.views.Get(place.Node.ID) == right {
			r := rectangle(place.Rect)
			if err := s.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.active() != right {
		t.Fatal("right pane did not regain focus")
	}
	if w.prompt == nil || w.prompt.session != right.Session {
		t.Fatalf("prompt did not follow pane: %+v", w.prompt)
	}
	// The bar is placed over the focused pane (the right half).
	tab = w.tabs.Tabs[w.tabs.Active]
	for _, place := range tab.Layout(w.room).Panes {
		if w.views.Get(place.Node.ID) == right {
			r := rectangle(place.Rect)
			if w.prompt.bounds.X < r.X || w.prompt.bounds.X+w.prompt.bounds.Width > r.X+r.Width+0.01 || w.prompt.bounds.Y < r.Y {
				t.Fatalf("prompt bounds %+v outside focused pane %+v", w.prompt.bounds, r)
			}
		}
	}
	if st := view.Session.SearchStatus(); st.Total != 0 || st.Text != "" {
		t.Fatalf("old pane search survived focus move: %+v", st)
	}
	if st := right.Session.SearchStatus(); st.Total == 0 || st.Text != "needle" {
		t.Fatalf("new pane search status = %+v", st)
	}

	// Opening settings removes the terminal and must close the bar.
	if !w.dispatch(action.Settings, false) {
		t.Fatal("settings did not open")
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prompt != nil {
		t.Fatalf("prompt survived entering settings: %+v", w.prompt)
	}
	if st := right.Session.SearchStatus(); st.Total != 0 || st.Text != "" {
		t.Fatalf("search survived entering settings: %+v", st)
	}
}

func TestFindBarControlsStatusAndCopyIsUserSelection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'needle one\\r\\nneedle two\\r\\nplain\\r\\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "plain") }) {
		t.Fatalf("output = %q", view.Session.Contents())
	}
	if err := s.Keys("ctrl+shift+f"); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("needle"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	// Wait for the search and paint, then check status wording through the
	// prompt's helper and the search's selected index.
	if !pumpUntil(t, s, func() bool { return view.Session.SearchStatus().Selected > 0 }) {
		t.Fatalf("search not selected: %+v", view.Session.SearchStatus())
	}
	st := view.Session.SearchStatus()
	if st.Total != 2 || st.Selected < 1 || st.Selected > 2 {
		t.Fatalf("status = %+v", st)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if _, ok := findNode(s, locales.FindPosition(st.Selected, st.Total), gfx.RoleStatus, 0); !ok {
		t.Fatalf("find bar lacks status label %q", locales.FindPosition(st.Selected, st.Total))
	}
	if got := promptStatus("needle", 0, 0, true); got != locales.FindNone() {
		t.Fatalf("pending empty status = %q, want %q", got, locales.FindNone())
	}
	if got := promptStatus("needle", 0, 3, true); got != locales.FindCount(3) {
		t.Fatalf("pending count status = %q, want %q", got, locales.FindCount(3))
	}
	if got := promptStatus("needle", 2, 3, false); got != locales.FindPosition(2, 3) {
		t.Fatalf("position status = %q, want %q", got, locales.FindPosition(2, 3))
	}
	// Up/down buttons are reachable and move the selected match.
	if _, ok := findNode(s, locales.FindPrevious(), gfx.RoleButton, 0); !ok {
		t.Fatal("find previous button missing")
	}
	next, ok := findNode(s, locales.FindNext(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("find next button missing")
	}
	before := st.Selected
	clickNode(t, s, next)
	if got := view.Session.SearchStatus().Selected; got == before {
		t.Fatalf("next button did not change selected: %+v", view.Session.SearchStatus())
	}
	// Enter and Shift+Enter move forward and back.
	mid := view.Session.SearchStatus().Selected
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	afterEnter := view.Session.SearchStatus().Selected
	if afterEnter == mid {
		t.Fatal("Enter did not select next match")
	}
	if err := s.Keys("shift+enter"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := view.Session.SearchStatus().Selected; got != mid {
		t.Fatalf("Shift+Enter selected %d, want back to %d", got, mid)
	}
	// A drag selection is the user's selection; Find/Next never replace it.
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	y := b.Y + ch/2
	if err := s.Press(b.X+1, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(b.X+4*cw-1, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(b.X+4*cw-1, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	// Clicking/typing in the find bar after dragging: keep selection and move
	// the search selection; SelectionText stays "need".
	clickNth(t, s, locales.FindNext(), gfx.RoleButton, 0)
	if got := view.SelectionText(); got != "need" {
		t.Fatalf("search changed user selection = %q, want need", got)
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prompt != nil {
		t.Fatal("Esc did not close the find bar")
	}
	if got := view.SelectionText(); got != "need" {
		t.Fatalf("closing find cleared user selection: %q", got)
	}
	if spans := view.Session.SearchSpans(50, 9); len(spans) != 0 {
		t.Fatalf("search highlight survived Esc: %+v", spans)
	}
	// Copy copies the user's selection, not the search's selected match.
	s.Driver().SetClipboard("")
	if err := s.Keys("ctrl+shift+c"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := s.Driver().Clipboard(); got != "need" {
		t.Fatalf("copy after find copied %q, want user selection need", got)
	}
}

func TestFindBarNarrowShowsPaneName(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'needle\\r\\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "needle") }) {
		t.Fatal("output missing")
	}
	if err := s.Keys("alt+shift+right"); err != nil {
		t.Fatal(err)
	}
	if err := s.Resize(320, 300); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("ctrl+shift+f"); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("needle"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prompt == nil {
		t.Fatal("prompt missing")
	}
	if w.prompt.bounds.Height != findHeight+findScopeHeight {
		t.Fatalf("narrow bar height = %v, want %v", w.prompt.bounds.Height, findHeight+findScopeHeight)
	}
	title := strings.TrimSpace(w.active().Session.Title())
	if title == "" {
		title = locales.Pane()
	}
	if n, ok := findNode(s, locales.FindInPane(title), gfx.RoleStatus, 0); !ok || n.Bounds.Width == 0 {
		t.Fatalf("narrow find bar lacks pane scope label %q", locales.FindInPane(title))
	}
}
