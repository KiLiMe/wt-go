// Package desktop owns the Viva window, its tabs and their terminal sessions.
package desktop

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/fault"
	"vivaterm/internal/layout"
	"vivaterm/internal/palette"
	"vivaterm/internal/pane"
	"vivaterm/internal/profile"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/pty"
	"vivaterm/internal/termview"
)

type Window struct {
	menu                   bool
	menuIndex              int
	menuX                  float32
	colors                 palette.Colors
	ui                     chrome
	transparentActive      bool
	transparencyLogged     bool
	transparencyLoggedOn   bool
	watch                  *app.DirectoryWatch
	found                  []profile.Found
	CloseWindow            func()
	MinimizeWindow         func() error
	setMenuBar             func([]app.Menu) error
	menuLanguage           string
	native                 *app.Window
	startDir               string
	prefs                  *preferences
	settingsTab            *pane.Tab
	badData                []byte
	explicit               bool
	question               *question
	questionNo             string
	questionReject         func()
	questionClipboard      *terminal.Session
	questionPaste          *terminal.Session
	questionSerial         uint64
	menuSerial             uint64
	modalOwner             modalToken
	activeModalKeys        map[modalKeyID]struct{}
	swallowModalKeys       map[modalKeyID]struct{}
	prompt                 *prompt
	pal                    *paletteState
	about                  *aboutState
	renaming               *renameState
	winMenu                *windowMenuState
	tabMenu                *tabMenuState
	termMenu               *terminalMenuState
	tabsList               *tabsListState
	tabStrip               tabStripState
	stripGeom              stripGeometry
	stripCorners           [2]stripCornerCache
	tabDrag                *tabDragState
	lastFocused            gfx.ID
	lastSettingsFocus      gfx.ID
	focusRestore           gfx.ID
	windowInactive         bool
	showFrames             bool
	shownTitle             string
	meter                  frameMeter
	tabs                   pane.Set
	views                  pane.Sessions[*termview.View]
	settings               store.Settings
	settingsData           []byte
	state                  windowState
	stateWritten           time.Time
	maximized              bool
	fullscreen             bool
	profiles               []profile.Profile
	device, defaultProfile profile.Profile
	inv                    app.Invalidator
	delivery               app.Delivery
	room                   layout.Rect
	focus                  pane.ID
	// err is what the bottom bar shows: the transient error when one is
	// present, else the settings.json fault. fileErr and transientErr are kept
	// apart so an E209/E301 never loses a still-present E201 and clearing the
	// transient error restores the file fault.
	err            error
	fileErr        error
	fileNote       string
	transientErr   error
	transientNote  string
	drag           float32
	relaunch       func() error
	appearanceStop func()

	// fontSource overrides the process-level font enumeration in tests; nil
	// uses processFontSource.
	fontSource    *fontSource
	fontsCatalog  fontCatalog
	fontsLoaded   bool
	fontsWaiting  bool
	fontWarned    string
	fontWarnedSet bool
	fontLog       func(string)

	// clipboardReader overrides the asynchronous system clipboard read in
	// tests; nil uses app.ClipboardTextAsync on a worker goroutine.
	clipboardReader  func(func(string, error))
	clipboardMu      sync.Mutex
	clipboardKnown   bool
	clipboardHasText bool
	clipboardSeq     uint64
	clipboardApplied uint64
	pasteMu          sync.Mutex
	pasteSeq         uint64
	pastePending     map[*terminal.Session]uint64
}

// Open opens a window at its default geometry, which is what tests and an
// embedding caller want; the application's window restores its saved state
// through OpenAt.
func Open(settings store.Settings, args []string) (*Window, error) {
	return openWindow(settings, args, "", false, nil)
}

func OpenAt(settings store.Settings, args []string, dir string) (*Window, error) {
	return openWindow(settings, args, dir, true, nil)
}

func openWindow(settings store.Settings, args []string, dir string, restore bool, fonts *fontSource) (*Window, error) {
	colors := palette.Resolve(settings)
	var state windowState
	if restore {
		state = loadWindowState()
	}
	if !windowMaximizeSupported(runtime.GOOS) {
		// Viva ignores Config.Maximized and never reports OnMaximize on macOS;
		// do not keep a saved flag the platform cannot restore or observe.
		state.Maximized = false
	}
	w := &Window{
		colors:     colors,
		ui:         resolveChrome(settings, colors),
		startDir:   dir,
		settings:   settings,
		explicit:   len(args) > 0,
		state:      state,
		maximized:  state.Maximized,
		fontSource: fonts,
	}
	language(settings.Language)
	found := discoverFound()
	w.found = found
	w.device = profile.Device(found)
	w.profiles = profile.Resolve(settings.Profiles, found)
	w.defaultProfile = profile.Default(w.profiles, settings.DefaultProfile, w.device)
	first := w.defaultProfile
	if settings.StartOn == store.StartNew {
		first = w.device
	}
	if len(args) > 0 {
		first = profile.Profile{Name: filepath.Base(args[0]), Command: args[0], Args: args[1:]}
		w.defaultProfile = first
	}
	// A shell that cannot start leaves the window open with an empty state and
	// the fault on its error strip, as the legacy window did; exiting would
	// hide a fixable profile behind a window that never appears.
	w.setError(w.openTab(first))
	return w, nil
}

// insertTab puts a tab where the settings say new tabs go, and shows it.
func (w *Window) insertTab(tab *pane.Tab) {
	w.cancelTabDrag()
	w.cancelTerminalPointerInteractions()
	w.clearHeldKeys()
	w.cancelPendingPastes()
	w.clearPreedit()
	if w.settings.NewTabPosition == "first" {
		w.tabs.Tabs = append([]*pane.Tab{tab}, w.tabs.Tabs...)
		w.tabs.Active = 0
		w.focus = 0
		w.revealTab()
		return
	}
	w.tabs.Add(tab)
	w.focus = 0
	w.revealTab()
}

// activateTab makes the tab at i the front one and forgets the pane focus
// remembered for the previous tab, so the next frame asks Viva for focus on
// the new tab's focused pane. Keeping the old focus would make switching from
// settings back to a terminal leave no focused text input.
func (w *Window) activateTab(i int) {
	if i < 0 || i >= len(w.tabs.Tabs) {
		return
	}
	if i == w.tabs.Active {
		w.revealTab()
		return
	}
	w.cancelTerminalPointerInteractions()
	w.clearHeldKeys()
	w.cancelPendingPastes()
	w.clearPreedit()
	w.tabs.Active = i
	w.focus = 0
	w.revealTab()
	w.syncTitle()
}

func (w *Window) syncError() {
	switch {
	case w.transientErr != nil:
		w.err = w.transientErr
	case w.fileErr != nil:
		w.err = w.fileErr
	default:
		w.err = nil
	}
}

// setError records a transient window error (E301, E209, find, paste). A nil
// clears the transient error and lets a still-present settings.json fault come
// back into the bar and the settings note.
func (w *Window) setError(err error) {
	if err != nil {
		w.transientErr = err
		w.syncError()
		return
	}
	oldNote := w.transientNote
	w.transientErr = nil
	w.transientNote = ""
	if w.prefs != nil && oldNote != "" && w.prefs.note == oldNote {
		if w.fileErr != nil {
			w.prefs.note = w.fileNote
		} else {
			w.prefs.note = ""
		}
	}
	w.syncError()
}

// setSettingsError records an error that came from settings.json, separately
// from transient errors. A nil clears only the file fault.
func (w *Window) setSettingsError(err error) {
	oldNote := w.fileNote
	w.fileErr = err
	if err != nil {
		w.fileNote = err.Error()
		if w.prefs != nil && (w.transientNote == "" || w.prefs.note != w.transientNote) {
			w.prefs.note = w.fileNote
		}
	} else {
		w.fileNote = ""
		if w.prefs != nil {
			if w.transientNote != "" && w.prefs.note == w.transientNote {
				// Keep the transient note visible until it clears; setError(nil)
				// restores the file note if one is still there.
			} else if w.prefs.note == oldNote {
				w.prefs.note = ""
			}
		}
	}
	w.syncError()
}

func (w *Window) clearSettingsError() { w.setSettingsError(nil) }

// restoreFileNote puts a still-present settings.json fault back in the footer
// when a settings tab opens or returns to the front without a transient note.
func (w *Window) restoreFileNote() {
	if w.prefs == nil || w.fileErr == nil {
		return
	}
	if w.transientNote != "" && w.prefs.note == w.transientNote {
		return
	}
	if w.prefs.note == "" {
		w.prefs.note = w.fileNote
	}
}

func (w *Window) Config() app.Config {
	config := app.Config{
		Title:          "vivaterm",
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: stripHeight,
		ClearColor:     app.Color{},
		Transparent:    true,
		WindowControls: w.captionStyle,
		MinWidth:       minWindowWidth, MinHeight: 180,
		Invalidator:         &w.inv,
		Delivery:            &w.delivery,
		OnTransparentChange: w.transparentChanged,
		OnCloseRequest:      w.requestClose, OnWake: w.wake,
		OnPointer: w.windowPointer, OnActivate: w.windowActivated, OnDeactivate: w.windowDeactivated, OnFocusLost: w.windowFocusLost,
		OnResize: w.windowResized, OnFrameChange: w.frameChanged, OnMaximize: w.maximizedChanged, OnFullscreen: w.fullscreenChanged,
		WindowTransparency: func() bool {
			return w.opacity(w.settings.BackgroundOpacity) < 1
		},
		Paint: w.paint, OnKey: w.key, OnShortcut: w.shortcutKey, TextInput: w.text, OnScroll: w.scroll,
	}
	return w.windowConfig(config)
}

func (w *Window) start(p profile.Profile) (pane.ID, error) {
	return w.startIn(p, "")
}

// startIn starts a terminal for p in dir when dir is not "", else in the
// profile's directory, the command line's, or the setting, in that order.
func (w *Window) startIn(p profile.Profile, dir string) (pane.ID, error) {
	args := p.CommandLine()
	if len(args) == 0 {
		args = w.device.CommandLine()
	}
	if len(args) == 0 {
		return 0, errors.New("no shell available")
	}
	path, err := exec.LookPath(sys.ExpandPath(args[0]))
	if err != nil {
		return 0, err
	}
	if dir == "" {
		dir = p.Dir
	}
	if dir == "" {
		dir = w.startDir
	}
	if dir == "" {
		dir = w.settings.StartDirectory
	}
	resolvedDir := sys.ExpandPath(sys.StartDir(dir))
	// Clipboard policy is fixed for the tab's lifetime: a change applies to
	// new tabs, as the settings page says. Ask mode defers reads to a prompt
	// in the window; deny installs no reader, so the library refuses them.
	readClipboard := w.settings.ClipboardRead == "allow" || w.settings.ClipboardRead == "ask"
	writeClipboard := w.settings.ClipboardWrite != "deny"
	hooks := terminal.Hooks{
		OnTitle:       func() { w.inv.Invalidate() },
		AskClipboard:  w.settings.ClipboardRead == "ask",
		ClipboardDeny: w.settings.ClipboardRead == "deny",
		ClipboardWrite: func(text string) bool {
			return writeClipboard && w.setClipboardText(text) == nil
		},
	}
	var session *terminal.Session
	if readClipboard {
		hooks.ClipboardReadAsync = func(done func(string, error)) {
			w.readClipboardAsyncDrop(done, func() {
				// Delivery.Post failed on the worker goroutine: only the
				// thread-safe queue cancellation runs here. The owner-thread
				// callback is never called after the window loop is gone.
				if session != nil {
					session.AbandonClipboardReads()
				}
			})
		}
	}
	s, err := terminal.StartWith(pty.Options{Path: path, Args: args, Dir: resolvedDir, Env: append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")}, hooks, w.inv.Invalidate)
	if err != nil {
		return 0, err
	}
	session = s
	view := &termview.View{Session: s, StartDir: resolvedDir}
	w.newView(view)
	return w.views.Add(view), nil
}

func (w *Window) openTab(p profile.Profile) error {
	return w.openTabIn(p, "")
}

// openTabIn opens a tab for p in dir when dir is not "", else where p starts.
func (w *Window) openTabIn(p profile.Profile, dir string) error {
	id, err := w.startIn(p, dir)
	if err != nil {
		return w.startFailed(p, err)
	}
	tab := pane.New(id)
	tab.ProfileName, tab.ProfileID, tab.Color, tab.Icon = p.Name, p.ID, p.Color, p.Icon
	if p.Command == "" && len(p.Args) == 0 {
		tab.Runs = programName(w.device.Command)
	}
	w.insertTab(tab)
	w.syncTitle()
	return nil
}

// startFailed logs a shell that could not start and answers with the fault
// line the window shows, naming the profile when it has a name.
func (w *Window) startFailed(p profile.Profile, err error) error {
	line := fault.Line(fault.ChildFailed, startFailed(p, err))
	log.Printf("vivaterm: %s", line)
	return errors.New(line)
}

func startFailed(p profile.Profile, err error) string {
	if p.Name == "" {
		return err.Error()
	}
	return p.Name + ": " + err.Error()
}

func (w *Window) split(dir layout.Dir) error {
	tab, ok := w.tabs.Front()
	if !ok || w.isSettingsTab(tab) || tab.Focus == nil || w.settings.MaxPanes > 0 && tab.Count() >= w.settings.MaxPanes {
		return nil
	}
	p := w.defaultProfile
	if tab.ProfileID != "" {
		p = profile.Default(w.profiles, tab.ProfileID, w.device)
	}
	startDir := ""
	if v := w.views.Get(tab.Focus.ID); v != nil {
		startDir = v.Directory()
	}
	id, err := w.startIn(p, startDir)
	if err != nil {
		return w.startFailed(p, err)
	}
	if !tab.Split(dir, id) {
		if v := w.views.Take(id); v != nil {
			w.forgetSessionClipboard(v.Session)
			v.Session.Close()
		}
		return nil
	}
	w.clearHeldKeys()
	w.cancelPendingPastes()
	w.clearPreedit()
	return nil
}

func (w *Window) closeTab(i int) {
	if i < 0 || i >= len(w.tabs.Tabs) {
		return
	}
	w.cancelTabDrag()
	w.dismiss()
	tab := w.tabs.Tabs[i]
	wasActive := i == w.tabs.Active
	w.tabs.Remove(i)
	if wasActive {
		w.clearHeldKeys()
		w.cancelPendingPastes()
		w.clearPreedit()
	}
	if tab == w.settingsTab {
		w.closeSettingsState()
	}
	w.cancelClipboardQuestion(tab)
	for _, id := range tab.IDs() {
		if v := w.views.Take(id); v != nil {
			w.forgetSessionClipboard(v.Session)
			v.Session.Close()
		}
	}
	w.focus = 0
	w.revealTab()
	w.syncTitle()
}

func (w *Window) Close() {
	w.closeWindowMenu()
	if w.appearanceStop != nil {
		w.appearanceStop()
		w.appearanceStop = nil
	}
	if w.watch != nil {
		w.watch.Close()
		w.watch = nil
	}
	w.flushState()
	for len(w.tabs.Tabs) > 0 {
		w.closeTab(w.tabs.Active)
	}
}

// isTerminalTarget reports whether id is a terminal pane hit in any tab.
func (w *Window) isTerminalTarget(id gfx.ID) bool {
	if id.IsZero() {
		return false
	}
	for _, tab := range w.tabs.Tabs {
		for _, n := range tab.Panes() {
			if terminalID(n.ID) == id {
				return true
			}
		}
	}
	return false
}

// clearPreedit ends input-method compositions on every terminal view when the
// terminal loses its keyboard context (non-terminal text provider, focus loss,
// tab/pane change, or a click on another control).
func (w *Window) clearPreedit() {
	for _, tab := range w.tabs.Tabs {
		for _, v := range w.views.All(tab) {
			if v != nil {
				v.ClearPreedit()
			}
		}
	}
}

func (w *Window) active() *termview.View {
	if t, ok := w.tabs.Front(); ok && t.Focus != nil {
		return w.views.Get(t.Focus.ID)
	}
	return nil
}

// clearHeldKeys forgets terminal presses whose releases must not be paired
// across a keyboard context change. Every terminal view owns its tracking;
// only the focused terminal can legitimately hold a key, and Viva may deliver
// an old target's release after another view became active.
func (w *Window) clearHeldKeys() {
	for _, tab := range w.tabs.Tabs {
		for _, v := range w.views.All(tab) {
			if v != nil {
				v.ForgetKeys()
			}
		}
	}
}

// focusPane moves a terminal tab's focus and drops held-key tracking when the
// focused pane actually changes.
func (w *Window) focusPane(tab *pane.Tab, node *pane.Node) {
	if tab == nil || node == nil || tab.Focus == node {
		return
	}
	w.clearPreedit()
	tab.Focus = node
	w.clearHeldKeys()
	w.cancelPendingPastes()
}

// movePaneFocus applies a directional pane-focus action and clears tracking
// only when focus moves to another pane.
func (w *Window) movePaneFocus(tab *pane.Tab, dir pane.Direction) {
	if tab == nil || w.isSettingsTab(tab) {
		return
	}
	before := tab.Focus
	tab.Move(dir, w.room)
	if tab.Focus != before {
		w.clearHeldKeys()
		w.cancelPendingPastes()
		w.clearPreedit()
	}
}

// text resolves the focused text provider and wraps its event handler so any
// printable character a modal or native text field consumes is recorded for
// the held-key swallow set. The wrapper is the single entry for every native
// text path (settings, palette, find, rename and the terminal).
func (w *Window) text(ctx app.TextInputContext) *app.TextInput {
	w.syncModalContext()
	input := w.rawText(ctx)
	if input == nil {
		return nil
	}
	inner := input.OnEvent
	if inner == nil && input.Editor != nil {
		// A provider that hands us its editor directly still goes through the
		// recording wrapper; the wrapper owns the native event now.
		editor := input.Editor
		input.Editor = nil
		input.State = app.TextStateOf(editor)
		inner = func(e app.TextEvent) (app.TextState, error) {
			e.Apply(editor)
			w.inv.Invalidate()
			return app.TextStateOf(editor), nil
		}
	}
	if inner == nil {
		return input
	}
	input.OnEvent = func(e app.TextEvent) (app.TextState, error) {
		w.syncModalContext()
		if e.Kind == app.TextInsert && w.hasModalContext() {
			w.noteModalText(e.Text)
		}
		return inner(e)
	}
	return input
}

func (w *Window) rawText(ctx app.TextInputContext) *app.TextInput {
	// Any non-terminal native text provider takes the keyboard away from the
	// terminal: drop its composition before returning the provider's own state.
	if w.about != nil || w.renaming != nil || w.question != nil {
		w.clearPreedit()
		if w.renaming != nil {
			return w.renameText()
		}
		return nil
	}
	if w.pal != nil {
		w.clearPreedit()
		return w.paletteText()
	}
	if w.tabsList != nil {
		w.clearPreedit()
		return w.tabsListText()
	}
	if w.menu || w.winMenu != nil || w.tabMenu != nil || w.termMenu != nil {
		w.clearPreedit()
		return nil
	}
	if w.showingSettings() {
		w.clearPreedit()
		return w.preferencesText(ctx)
	}
	if w.prompt != nil {
		w.clearPreedit()
		return w.promptText()
	}
	if v := w.active(); v != nil {
		input := v.Text(ctx)
		if input == nil {
			return nil
		}
		event := input.OnEvent
		input.OnEvent = func(e app.TextEvent) (app.TextState, error) {
			if e.Kind == app.TextPaste && w.guardPaste(v.Session, e.Text) {
				return app.TextState{}, nil
			}
			return event(e)
		}
		return input
	}
	return nil
}

func (w *Window) scroll(e gfx.ScrollEvent) gfx.EventResult {
	if w.about != nil || w.renaming != nil || w.question != nil || w.winMenu != nil || w.tabMenu != nil || w.termMenu != nil {
		return gfx.EventResult{Handled: true}
	}
	if w.pal != nil {
		return w.paletteScroll(e)
	}
	if w.tabsList != nil {
		return w.tabsListScroll(e)
	}
	if w.menu {
		if e.DeltaY == 0 {
			return gfx.EventResult{Handled: true}
		}
		d := 1
		if e.DeltaY < 0 {
			d = -1
		}
		w.menuIndex = max(0, min(len(w.choices())-1, w.menuIndex+d))
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if e.Y >= 0 && e.Y < stripHeight {
		by := e.DeltaX
		if by == 0 {
			by = e.DeltaY
		}
		if by != 0 {
			w.scrollTabs(by)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{Handled: true}
	}
	if w.showingSettings() {
		return w.preferencesScroll(e)
	}
	if tab, ok := w.tabs.Front(); ok {
		for _, id := range tab.IDs() {
			if e.Target == terminalID(id) {
				return w.views.Get(id).Scroll(e)
			}
		}
	}
	return gfx.EventResult{}
}

func opacityOf(v float64) float64 {
	switch {
	case v <= 0, v > 1:
		return 1
	case v < .3:
		return .3
	}
	return v
}
