package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vivaterm/internal/pane"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/legacy/internal/ui"
	"vivaterm/locales"
)

// settingsDir points the settings path at a directory of this test's own.
func settingsDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	return dir
}

// TestLoadKeepsTheOriginal covers a file that is not settings: load answers
// with no settings, so a caller cannot mistake defaults for what the file said,
// and with the bytes the file held.
func TestLoadKeepsTheOriginal(t *testing.T) {
	settingsDir(t)
	bad := []byte("{oops")
	if err := sys.WriteSettings(bad); err != nil {
		t.Fatal(err)
	}
	settings, data, _, err := load()
	if err == nil {
		t.Fatal("loaded a file that is not settings")
	}
	if !store.Equal(settings, store.Settings{}) {
		t.Errorf("settings = %+v, want none: a rejected file is not partly applied", settings)
	}
	if !bytes.Equal(data, bad) {
		t.Errorf("data = %q, want the original", data)
	}
	onDisk, ok, err := sys.ReadSettings()
	if err != nil || !ok {
		t.Fatalf("read: %v, %v", err, ok)
	}
	if !bytes.Equal(onDisk, bad) {
		t.Errorf("file = %q, want the original", onDisk)
	}
}

// TestNewAppKeepsABadFile covers the window opening on a bad file: it shows
// the defaults, says why on the settings page, and keeps the original.
func TestNewAppKeepsABadFile(t *testing.T) {
	settingsDir(t)
	bad := []byte("{oops")
	if err := sys.WriteSettings(bad); err != nil {
		t.Fatal(err)
	}
	a := newApp("")
	if a.configErr == "" {
		t.Fatal("no note about the bad file")
	}
	if !strings.Contains(a.configErr, "settings.json") || !strings.Contains(a.configErr, "bad-") {
		t.Errorf("configErr = %q, want the file and where it was kept", a.configErr)
	}
	if !bytes.Equal(a.badData, bad) {
		t.Errorf("badData = %q, want the original", a.badData)
	}
	if !store.Equal(a.saved, store.Default()) {
		t.Error("saved settings are not the defaults")
	}
	dir, err := sys.ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	archives, err := filepath.Glob(filepath.Join(dir, "settings.json.bad-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(archives) != 1 {
		t.Errorf("archives = %v, want one", archives)
	}
}

// TestReloadKeepsABadFileOnce covers the watcher seeing the same bad file
// every second: it reports it once, and keeps one copy.
func TestReloadKeepsABadFileOnce(t *testing.T) {
	settingsDir(t)
	a := &App{settings: store.Default(), saved: store.Default(), savedData: []byte("{}")}
	bad := []byte("{oops")
	a.reload(bad)
	if a.configErr == "" {
		t.Fatal("no note about the bad file")
	}
	if !bytes.Equal(a.badData, bad) {
		t.Errorf("badData = %q, want the original", a.badData)
	}
	a.reload(bad)
	dir, err := sys.ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	archives, err := filepath.Glob(filepath.Join(dir, "settings.json.bad-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(archives) != 1 {
		t.Errorf("archives = %v, want one", archives)
	}
}

// TestRefreshForgetsABadFileThatIsGone covers a file that was not settings and
// then was deleted: reading it again says nothing about it, so the settings
// page does not keep explaining a file that is no longer there.
func TestRefreshForgetsABadFileThatIsGone(t *testing.T) {
	settingsDir(t)
	bad := []byte("{oops")
	if err := sys.WriteSettings(bad); err != nil {
		t.Fatal(err)
	}
	a := &App{settings: store.Default(), saved: store.Default(), savedData: []byte("{}")}
	a.reload(bad)
	if a.configErr == "" || a.badData == nil {
		t.Fatal("the bad file was not reported")
	}

	path, err := sys.SettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	a.refreshSettings()
	if a.configErr != "" {
		t.Errorf("configErr = %q, want none for a file that is gone", a.configErr)
	}
	if a.badData != nil {
		t.Errorf("badData = %q, want none for a file that is gone", a.badData)
	}
	if note := a.settingsNote(); note != "" {
		t.Errorf("note = %q, want none", note)
	}
}

// TestPollForgetsABadFileThatIsGone covers the watcher seeing the bad file
// deleted: it clears the reason once, and goes on reading without dispatching
// anything while there is no file to read.
func TestPollForgetsABadFileThatIsGone(t *testing.T) {
	settingsDir(t)
	bad := []byte("{oops")
	if err := sys.WriteSettings(bad); err != nil {
		t.Fatal(err)
	}
	a := &App{settings: store.Default(), saved: store.Default(), savedData: []byte("{}")}
	a.reload(bad)
	if a.configErr == "" || a.badData == nil {
		t.Fatal("the bad file was not reported")
	}

	path, err := sys.SettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	calls := 0
	dispatch := func(fn func()) {
		calls++
		fn()
	}
	a.poll(dispatch)
	if calls != 1 {
		t.Fatalf("dispatched %d times, want one", calls)
	}
	if a.configErr != "" {
		t.Errorf("configErr = %q, want none for a file that is gone", a.configErr)
	}
	if a.badData != nil {
		t.Errorf("badData = %q, want none for a file that is gone", a.badData)
	}

	a.poll(dispatch)
	if calls != 1 {
		t.Errorf("dispatched %d times for a file that stays gone, want one", calls)
	}
}

// settingsApp is a window whose file already holds the settings.
func settingsApp(t *testing.T, s store.Settings) (*App, []byte) {
	t.Helper()
	data, err := store.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := sys.WriteSettings(data); err != nil {
		t.Fatal(err)
	}
	a := &App{settings: s.Clone(), saved: s.Clone(), savedData: data}
	a.file.markSeen(data)
	return a, data
}

// TestPollAppliesExternalChangeOnce covers the watcher taking a file another
// program wrote, and not waking the window again while it stays the same.
func TestPollAppliesExternalChangeOnce(t *testing.T) {
	settingsDir(t)
	base := store.Default()
	a, _ := settingsApp(t, base)

	next := base.Clone()
	next.Theme = "light"
	nextData, err := store.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	if err := sys.WriteSettings(nextData); err != nil {
		t.Fatal(err)
	}

	calls := 0
	dispatch := func(fn func()) {
		calls++
		fn()
	}
	a.poll(dispatch)
	if calls != 1 {
		t.Fatalf("dispatched %d times, want one", calls)
	}
	if a.settings.Theme != "light" {
		t.Errorf("theme = %q, want the file's light", a.settings.Theme)
	}
	if !bytes.Equal(a.savedData, nextData) {
		t.Error("savedData is not the file the watcher took")
	}

	a.poll(dispatch)
	if calls != 1 {
		t.Errorf("dispatched %d times for an unchanged file, want one", calls)
	}
}

// TestSaveRefusesToOverwriteExternalChange covers a save that would lose a
// valid change another program made after the window read the file.
func TestSaveRefusesToOverwriteExternalChange(t *testing.T) {
	settingsDir(t)
	base := store.Default()
	a, baseData := settingsApp(t, base)

	next := base.Clone()
	next.Language = "en"
	nextData, err := store.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	if err := sys.WriteSettings(nextData); err != nil {
		t.Fatal(err)
	}

	a.settings.Font.Size = 14
	a.SaveSettings()

	onDisk, ok, err := sys.ReadSettings()
	if err != nil || !ok {
		t.Fatalf("read: %v, %v", err, ok)
	}
	if !bytes.Equal(onDisk, nextData) {
		t.Errorf("file = %q, want the external change", onDisk)
	}
	if !bytes.Equal(a.savedData, baseData) {
		t.Error("savedData changed for a save that wrote nothing")
	}
	if !strings.Contains(a.settingsNote(), "settings.json") {
		t.Errorf("note = %q, want the conflict", a.settingsNote())
	}
}

// TestDirtyDraftKeepsExternalChange covers a draft in the way of a valid
// external change: the draft stays, saving is refused, and discarding takes
// the file.
func TestDirtyDraftKeepsExternalChange(t *testing.T) {
	settingsDir(t)
	base := store.Default()
	a, baseData := settingsApp(t, base)
	a.settings.Theme = "light"

	next := base.Clone()
	next.Font.Size = 14
	nextData, err := store.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	if err := sys.WriteSettings(nextData); err != nil {
		t.Fatal(err)
	}

	calls := 0
	a.poll(func(fn func()) {
		calls++
		fn()
	})
	if calls != 1 {
		t.Fatalf("dispatched %d times, want one", calls)
	}
	if a.settings.Font.Size == 14 {
		t.Error("the draft took the external change")
	}
	if a.settings.Theme != "light" {
		t.Error("the draft changed")
	}
	if !bytes.Equal(a.savedData, baseData) {
		t.Error("savedData changed while the draft was in the way")
	}
	if !strings.Contains(a.settingsNote(), "settings.json") {
		t.Errorf("note = %q, want the conflict", a.settingsNote())
	}

	a.SaveSettings()
	onDisk, ok, err := sys.ReadSettings()
	if err != nil || !ok {
		t.Fatalf("read: %v, %v", err, ok)
	}
	if !bytes.Equal(onDisk, nextData) {
		t.Errorf("file = %q, want the external change", onDisk)
	}

	a.DiscardSettings()
	if a.settings.Font.Size != 14 {
		t.Errorf("font size = %v, want the file's 14", a.settings.Font.Size)
	}
	if !bytes.Equal(a.savedData, nextData) {
		t.Error("savedData is not the file discarding took")
	}
}

// TestBadFileNoteSurvivesPageSwitchAndDiscard covers the note about a file
// that is not settings: it is why the page shows defaults, so changing pages
// or discarding a draft must not hide it.
func TestBadFileNoteSurvivesPageSwitchAndDiscard(t *testing.T) {
	settingsDir(t)
	bad := []byte("{oops")
	if err := sys.WriteSettings(bad); err != nil {
		t.Fatal(err)
	}
	a := &App{settings: store.Default(), saved: store.Default(), savedData: []byte("{}")}
	a.reload(bad)
	if a.configErr == "" {
		t.Fatal("no note about the bad file")
	}

	a.settingsTab = &pane.Tab{Name: "Settings"}
	a.SelectSettingsPage(ui.PageGeneral)
	if !strings.Contains(a.settingsNote(), "settings.json") {
		t.Errorf("note after a page switch = %q, want the bad file", a.settingsNote())
	}

	a.DiscardSettings()
	if !strings.Contains(a.settingsNote(), "settings.json") {
		t.Errorf("note after discard = %q, want the bad file", a.settingsNote())
	}
}

// TestReloadKeepsRunningSettingsForOutOfRangeFile covers the whole-file
// decision: a file with one setting outside its range is not half applied, and
// the window keeps the settings it was already running.
func TestReloadKeepsRunningSettingsForOutOfRangeFile(t *testing.T) {
	settingsDir(t)
	base := store.Default()
	base.Font.Size = 14
	a := &App{settings: base.Clone(), saved: base.Clone(), savedData: []byte("old")}
	bad := []byte(`{"language":"en","font":{"size":0}}`)
	a.reload(bad)
	if a.settings.Font.Size != 14 {
		t.Errorf("font size = %v, want the running 14", a.settings.Font.Size)
	}
	if a.settings.Language != "" {
		t.Errorf("language = %q, want the running empty one", a.settings.Language)
	}
	if !strings.Contains(a.configErr, "font.size") {
		t.Errorf("configErr = %q, want it to name font.size", a.configErr)
	}
	if !bytes.Equal(a.badData, bad) {
		t.Error("badData is not the rejected file")
	}
}

// TestPollWaitsForBadBytesToSettle covers an editor still writing: changing
// bad bytes are not kept, and the same bad bytes seen twice are kept once.
func TestPollWaitsForBadBytesToSettle(t *testing.T) {
	settingsDir(t)
	a, _ := settingsApp(t, store.Default())
	calls := 0
	dispatch := func(fn func()) {
		calls++
		fn()
	}

	first := []byte(`{"font":`)
	if err := sys.WriteSettings(first); err != nil {
		t.Fatal(err)
	}
	a.poll(dispatch)
	if calls != 0 {
		t.Fatalf("dispatched %d times for a half-written file, want none", calls)
	}

	second := []byte(`{"font":{"size":`)
	if err := sys.WriteSettings(second); err != nil {
		t.Fatal(err)
	}
	a.poll(dispatch)
	if calls != 0 {
		t.Fatalf("dispatched %d times while the bytes changed, want none", calls)
	}

	if err := sys.WriteSettings(second); err != nil {
		t.Fatal(err)
	}
	a.poll(dispatch)
	if calls != 1 {
		t.Fatalf("dispatched %d times for settled bad bytes, want one", calls)
	}

	dir, err := sys.ConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	archives, err := filepath.Glob(filepath.Join(dir, "settings.json.bad-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(archives) != 1 {
		t.Fatalf("archives = %v, want one", archives)
	}

	a.poll(dispatch)
	if calls != 1 {
		t.Errorf("dispatched %d times for unchanged bad bytes, want one", calls)
	}
	archives, err = filepath.Glob(filepath.Join(dir, "settings.json.bad-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(archives) != 1 {
		t.Errorf("archives = %v, want one after an unchanged read", archives)
	}
}

// TestPollShowsAReadErrorOnce covers a file that cannot be read: the read
// error is shown once, an unchanged error does not wake the window again, and
// the note goes when the file can be read again.
func TestPollShowsAReadErrorOnce(t *testing.T) {
	dir := settingsDir(t)
	a, data := settingsApp(t, store.Default())
	path, err := sys.SettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	// A directory where the file should be: ReadFile answers "is a directory"
	// on every platform, which is the read error the watcher has to survive.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(filepath.Join(dir, "wt-go")) })

	calls := 0
	dispatch := func(fn func()) {
		calls++
		fn()
	}
	a.poll(dispatch)
	if calls != 1 {
		t.Fatalf("dispatched %d times for a read error, want one", calls)
	}
	if a.note == "" {
		t.Fatal("the read error is not shown")
	}
	note := a.note

	a.poll(dispatch)
	if calls != 1 {
		t.Errorf("dispatched %d times for the same read error, want one", calls)
	}
	if a.note != note {
		t.Errorf("note = %q, want the one already shown %q", a.note, note)
	}

	// The file is readable again, holding what the window already shows: the
	// note goes, and the content is not taken a second time.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := sys.WriteSettings(data); err != nil {
		t.Fatal(err)
	}
	a.poll(dispatch)
	if calls != 2 {
		t.Fatalf("dispatched %d times for a file that reads again, want two", calls)
	}
	if a.note != "" {
		t.Errorf("note = %q, want none once the file reads", a.note)
	}
	if a.configErr != "" || a.badData != nil {
		t.Errorf("configErr = %q badData = %q, want none", a.configErr, a.badData)
	}

	a.poll(dispatch)
	if calls != 2 {
		t.Errorf("dispatched %d times for an unchanged readable file, want two", calls)
	}
}

// TestPollTakesAnEmptiedFileAsBad covers a file that was not settings and was
// then emptied rather than deleted: emptied is a file with no settings in it,
// so the reason names it, and the settings the window runs stay.
func TestPollTakesAnEmptiedFileAsBad(t *testing.T) {
	settingsDir(t)
	bad := []byte("{oops")
	if err := sys.WriteSettings(bad); err != nil {
		t.Fatal(err)
	}
	a := &App{settings: store.Default(), saved: store.Default(), savedData: []byte("{}")}
	a.reload(bad)
	if a.configErr == "" || a.badData == nil {
		t.Fatal("the bad file was not reported")
	}
	running := a.settings.Clone()

	if err := sys.WriteSettings([]byte{}); err != nil {
		t.Fatal(err)
	}

	calls := 0
	dispatch := func(fn func()) {
		calls++
		fn()
	}
	a.poll(dispatch)
	if calls != 1 {
		t.Fatalf("dispatched %d times for an emptied file, want one", calls)
	}
	if a.configErr == "" {
		t.Error("an emptied file is not reported")
	}
	if !store.Equal(a.settings, running) {
		t.Errorf("settings = %+v, want the ones the window runs", a.settings)
	}
	a.poll(dispatch)
	if calls != 1 {
		t.Errorf("dispatched %d times for an emptied file that stays, want one", calls)
	}
}

// TestReloadDoesNotRepeatTheFileItShows covers the watcher being handed the
// bytes the window already runs on: nothing is taken again, the settings page
// is not woken, and running it twice changes nothing.
func TestReloadDoesNotRepeatTheFileItShows(t *testing.T) {
	dir := settingsDir(t)
	s := store.Default()
	s.Theme = "light"
	a, data := settingsApp(t, s)
	a.note = locales.SettingsChangedNote()

	a.reload(data)
	if a.note != "" {
		t.Errorf("note = %q, want the note about a change cleared", a.note)
	}
	if !bytes.Equal(a.savedData, data) {
		t.Error("savedData changed for bytes the window already runs on")
	}
	a.reload(data)
	if a.note != "" || a.configErr != "" {
		t.Errorf("note = %q configErr = %q, want neither on a second pass", a.note, a.configErr)
	}
	archives, err := filepath.Glob(filepath.Join(dir, "wt-go", "settings.json.bad-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(archives) != 0 {
		t.Errorf("archives = %v, want none: the bytes are the settings it shows", archives)
	}
}

// TestPollSkipsTheBytesItAlreadyTook covers the watcher reading the file the
// window wrote itself: the content is what it shows, so nothing is dispatched.
func TestPollSkipsTheBytesItAlreadyTook(t *testing.T) {
	settingsDir(t)
	a, _ := settingsApp(t, store.Default())
	calls := 0
	a.poll(func(fn func()) {
		calls++
		fn()
	})
	if calls != 0 {
		t.Errorf("dispatched %d times for the file it already took, want none", calls)
	}
}

// TestPollWaitsForASaveOvertakenByAnEdit covers reload being handed bytes the
// disk no longer holds: they are not recorded as seen, so the next read takes
// the newer file instead of skipping it as already shown.
func TestPollWaitsForASaveOvertakenByAnEdit(t *testing.T) {
	settingsDir(t)
	a, _ := settingsApp(t, store.Default())

	read := []byte(`{"theme":"light"}`)
	onDisk := []byte(`{"theme":"dark"}`)
	if err := sys.WriteSettings(onDisk); err != nil {
		t.Fatal(err)
	}
	a.reload(read)
	if !a.file.changed(onDisk) {
		t.Error("the file the disk holds was recorded as seen")
	}

	calls := 0
	a.poll(func(fn func()) {
		calls++
		fn()
	})
	if calls != 1 {
		t.Fatalf("dispatched %d times for the newer file, want one", calls)
	}
	if a.settings.Theme != "dark" {
		t.Errorf("theme = %q, want the file's dark", a.settings.Theme)
	}
}
