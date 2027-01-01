//go:build linux || darwin

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/action"
	"vivaterm/internal/store"
	"vivaterm/internal/termview"
	"vivaterm/locales"
)

// repeatFixture runs a shell that waits for one raw byte into leak. A leaked
// repeat writes that byte; a swallowed repeat leaves the file absent.
type repeatFixture struct {
	t    *testing.T
	w    *Window
	s    *headless.Session
	view *termview.View
	leak string
}

func openRepeatFixture(t *testing.T) *repeatFixture {
	t.Helper()
	dir := t.TempDir()
	leak := filepath.Join(dir, "leak")
	script := filepath.Join(dir, "read-one.sh")
	body := "#!/bin/sh\n" +
		"stty raw -echo 2>/dev/null || true\n" +
		"printf 'READY\\r\\n'\n" +
		"dd bs=1 count=1 of=" + shellQuotePath(leak) + " 2>/dev/null\n" +
		"sleep 1\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", script)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatalf("leak script did not start: %q", view.Session.Contents())
	}
	time.Sleep(25 * time.Millisecond) // let dd reach its read
	return &repeatFixture{t: t, w: w, s: s, view: view, leak: leak}
}

// sendKey mirrors Viva's dispatch: a printable key first reaches OnShortcut,
// and only an unhandled one falls through to native text insertion; a named
// key reaches OnKey.
func (f *repeatFixture) sendKey(e gfx.KeyEvent) bool {
	if e.Key == gfx.KeyUnknown {
		if f.w.shortcutKey(e).Handled {
			return true
		}
		if input := f.w.text(app.TextInputContext{}); input != nil && input.OnEvent != nil {
			_, _ = input.OnEvent(app.TextEvent{Kind: app.TextInsert, Text: e.Text})
		}
		return false
	}
	return f.w.key(e).Handled
}

func (f *repeatFixture) noLeak() {
	f.t.Helper()
	time.Sleep(50 * time.Millisecond)
	if data, err := os.ReadFile(f.leak); err == nil && len(data) > 0 {
		f.t.Fatalf("repeat leaked %q into the terminal", data)
	}
}

func (f *repeatFixture) waitLeak(want string) {
	f.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if data, err := os.ReadFile(f.leak); err == nil && string(data) == want {
			return
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("terminal never received %q; screen %q", want, f.view.Session.Contents())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestRepeatAfterProfileMenuCloseIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	if err := f.s.ClickLabel(locales.Profiles()); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if !f.w.menu {
		t.Fatal("profile menu did not open")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}) {
		t.Fatal("profile menu did not consume printable a")
	}
	if err := f.s.Click(900, 550); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if f.w.menu {
		t.Fatal("outside click did not close the profile menu")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: true}) {
		t.Fatal("repeat a was not swallowed after profile menu closed")
	}
	f.noLeak()
	// A fresh non-repeat press clears the stale swallow and reaches the terminal.
	if f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}) {
		t.Fatal("fresh a was swallowed")
	}
	f.waitLeak("a")
}

func TestRepeatAfterAboutBackdropCloseIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.openAbout()
	f.s.Frame()
	if f.w.about == nil {
		t.Fatal("About did not open")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}) {
		t.Fatal("About did not consume printable a")
	}
	if err := f.s.Click(20, 300); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if f.w.about != nil {
		t.Fatal("backdrop click did not close About")
	}
	if !pumpUntil(t, f.s, func() bool { return terminalFocused(f.s) }) {
		t.Fatal("terminal focus was not restored after About closed")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: true}) {
		t.Fatal("repeat a was not swallowed after About closed")
	}
	f.noLeak()
}

func TestRepeatAfterFindCloseIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.openFind()
	f.s.Frame()
	if f.w.prompt == nil {
		t.Fatal("find bar did not open")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyDown}) {
		t.Fatal("find bar did not consume Down")
	}
	if err := f.s.ClickLabel(locales.Close()); err != nil {
		t.Fatalf("find close button: %v", err)
	}
	f.s.Frame()
	if f.w.prompt != nil {
		t.Fatal("find bar did not close")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true}) {
		t.Fatal("repeat Down was not swallowed after find closed")
	}
	f.noLeak()
}

func TestRepeatAfterSettingsCancelIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.dispatch(action.Settings, false)
	f.s.Frame()
	if !f.w.showingSettings() {
		t.Fatal("settings did not open")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyDown}) {
		t.Fatal("settings did not consume Down")
	}
	if err := f.s.ClickLabel(locales.Cancel()); err != nil {
		t.Fatalf("settings cancel: %v", err)
	}
	f.s.Frame()
	if f.w.showingSettings() {
		t.Fatal("Cancel did not close settings")
	}
	if !pumpUntil(t, f.s, func() bool { return terminalFocused(f.s) }) {
		t.Fatal("terminal focus was not restored after settings closed")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true}) {
		t.Fatal("repeat Down was not swallowed after settings closed")
	}
	f.noLeak()
}

func TestRepeatAfterSettingsTextCancelIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.dispatch(action.Settings, false)
	f.s.Frame()
	if err := f.s.ClickLabel(locales.SearchSettings()); err != nil {
		t.Fatalf("search field: %v", err)
	}
	if err := f.s.Type("a"); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if f.w.prefs.search != "a" {
		t.Fatalf("search = %q, want a", f.w.prefs.search)
	}
	// While settings is still open, a printable repeat passes to the editor.
	if f.w.shortcutKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: true}).Handled {
		t.Fatal("palette/settings text printable repeat was swallowed while open")
	}
	if err := f.s.Type("a"); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if f.w.prefs.search != "aa" {
		t.Fatalf("repeat text input = %q, want aa", f.w.prefs.search)
	}
	if err := f.s.ClickLabel(locales.Cancel()); err != nil {
		t.Fatalf("settings cancel: %v", err)
	}
	f.s.Frame()
	if f.w.showingSettings() {
		t.Fatal("Cancel did not close settings")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: true}) {
		t.Fatal("repeat a was not swallowed after settings text closed")
	}
	f.noLeak()
}

func TestRepeatAfterSettingsPopupCloseIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.dispatch(action.Settings, false)
	f.s.Frame()
	clickSetting(t, f.s, f.w, locales.Appearance())
	clickSetting(t, f.s, f.w, locales.Theme())
	f.s.Frame()
	if f.w.prefs.popup == nil {
		t.Fatal("theme popup did not open")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}) {
		t.Fatal("popup did not consume printable a")
	}
	if err := f.s.Click(5, 300); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if f.w.prefs.popup != nil {
		t.Fatal("outside click did not close the popup")
	}
	if err := f.s.ClickLabel(locales.Cancel()); err != nil {
		t.Fatalf("settings cancel: %v", err)
	}
	f.s.Frame()
	if f.w.showingSettings() {
		t.Fatal("Cancel did not close settings")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: true}) {
		t.Fatal("repeat a was not swallowed after popup and settings closed")
	}
	f.noLeak()
}

func TestRepeatAfterConfirmButtonCloseIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.ask(question{title: "q", body: "b", yes: locales.Ok()})
	f.s.Frame()
	if f.w.question == nil {
		t.Fatal("question did not open")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}) {
		t.Fatal("question did not consume printable a")
	}
	ok, found := findNode(f.s, locales.Ok(), gfx.RoleButton, 0)
	if !found {
		t.Fatal("OK button not found")
	}
	clickNode(t, f.s, ok)
	if f.w.question != nil {
		t.Fatal("OK did not close the question")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: true}) {
		t.Fatal("repeat a was not swallowed after OK closed the question")
	}
	f.noLeak()
}

func TestRepeatAfterPaletteBackdropCloseIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.openPalette()
	f.s.Frame()
	if f.w.pal == nil {
		t.Fatal("palette did not open")
	}
	if err := f.s.Type("a"); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if got := f.w.pal.editor.String(); got != "a" {
		t.Fatalf("palette query = %q, want a", got)
	}
	if err := f.s.Click(900, 550); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if f.w.pal != nil {
		t.Fatal("backdrop click did not close palette")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: true}) {
		t.Fatal("repeat a was not swallowed after palette closed")
	}
	f.noLeak()
}

func TestRepeatAfterFindTextCloseIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.openFind()
	f.s.Frame()
	if err := f.s.Type("a"); err != nil {
		t.Fatalf("find type: %v", err)
	}
	f.s.Frame()
	if f.w.prompt == nil || f.w.prompt.query != "a" {
		t.Fatalf("find query = %+v", f.w.prompt)
	}
	if err := f.s.ClickLabel(locales.Close()); err != nil {
		t.Fatalf("find close: %v", err)
	}
	f.s.Frame()
	if f.w.prompt != nil {
		t.Fatal("find bar did not close")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: true}) {
		t.Fatal("repeat a was not swallowed after find closed")
	}
	f.noLeak()
}

func TestRepeatAfterRenameTextCancelIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.beginRename(0)
	f.s.Frame()
	if err := f.s.Type("z"); err != nil {
		t.Fatalf("rename type: %v", err)
	}
	f.s.Frame()
	if f.w.renaming == nil || !strings.Contains(f.w.renaming.editor.String(), "z") {
		t.Fatalf("rename editor = %+v", f.w.renaming)
	}
	if err := f.s.ClickLabel(locales.Cancel()); err != nil {
		t.Fatalf("rename cancel: %v", err)
	}
	f.s.Frame()
	if f.w.renaming != nil {
		t.Fatal("rename did not close")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "z", Repeat: true}) {
		t.Fatal("repeat z was not swallowed after rename closed")
	}
	f.noLeak()
}

// TestRepeatAfterSettingsTabCloseIsSwallowed covers QA P2: plain Tab focus
// traversal in settings is a modal key too, while Ctrl+Tab stays a live global
// shortcut.
func TestRepeatAfterSettingsTabCloseIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.dispatch(action.Settings, false)
	f.s.Frame()
	if !f.w.showingSettings() {
		t.Fatal("settings did not open")
	}
	if f.w.key(gfx.KeyEvent{Key: gfx.KeyTab}).Handled {
		t.Fatal("plain Tab should be left to Viva focus traversal")
	}
	if err := f.s.ClickLabel(locales.Cancel()); err != nil {
		t.Fatalf("settings cancel: %v", err)
	}
	f.s.Frame()
	if f.w.showingSettings() {
		t.Fatal("settings did not close")
	}
	if !pumpUntil(t, f.s, func() bool { return terminalFocused(f.s) }) {
		t.Fatal("terminal focus was not restored after settings closed")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyTab, Repeat: true}) {
		t.Fatal("repeat Tab was not swallowed after settings closed")
	}
	f.noLeak()
	// A fresh press clears the stale entry and reaches the terminal as a tab.
	f.sendKey(gfx.KeyEvent{Key: gfx.KeyTab})
	f.waitLeak("\t")
}

// TestHasModalContextClearsAfterOverlayClose covers QA P2: serial numbers
// alone must not keep hasModalContext true after an overlay closes, or every
// later terminal TextInsert would be recorded into activeModalKeys.
func TestHasModalContextClearsAfterOverlayClose(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.openAbout()
	f.s.Frame()
	f.w.closeAbout()
	f.w.syncModalContext()
	if f.w.hasModalContext() {
		t.Fatal("hasModalContext stayed true after About closed")
	}
	f.w.noteModalText("q")
	if len(f.w.activeModalKeys) != 0 {
		t.Fatalf("terminal text was recorded with no modal: %v", f.w.activeModalKeys)
	}

	f.w.menu = true
	f.w.menuSerial++
	f.s.Frame()
	f.w.closeProfileMenu()
	f.w.syncModalContext()
	if f.w.menuSerial == 0 || f.w.hasModalContext() {
		t.Fatalf("profile menu serial=%d hasModal=%v", f.w.menuSerial, f.w.hasModalContext())
	}
	f.w.noteModalText("q")
	if len(f.w.activeModalKeys) != 0 {
		t.Fatalf("terminal text was recorded after profile menu closed: %v", f.w.activeModalKeys)
	}

	f.w.ask(question{title: "?", yes: "OK"})
	f.s.Frame()
	if !f.w.hasModalContext() {
		t.Fatal("question context is not active")
	}
	f.w.answer(true)
	f.s.Frame()
	f.w.syncModalContext()
	if f.w.questionSerial == 0 || f.w.hasModalContext() {
		t.Fatalf("question serial=%d hasModal=%v", f.w.questionSerial, f.w.hasModalContext())
	}
	if !pumpUntil(t, f.s, func() bool { return terminalFocused(f.s) }) {
		t.Fatal("terminal focus was not restored after question")
	}
	if err := f.s.Type("a"); err != nil {
		t.Fatalf("terminal type after overlays: %v", err)
	}
	if len(f.w.activeModalKeys) != 0 {
		t.Fatalf("terminal TextInsert recorded into activeModalKeys: %v", f.w.activeModalKeys)
	}
	f.waitLeak("a")
}
