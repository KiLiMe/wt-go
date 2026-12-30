// Package desktop owns the Viva window, its tabs and their terminal sessions.
package desktop

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"wtgo/internal/layout"
	"wtgo/internal/palette"
	"wtgo/internal/pane"
	"wtgo/internal/profile"
	"wtgo/internal/store"
	"wtgo/internal/sys"
	"wtgo/internal/terminal"
	"wtgo/internal/terminal/pty"
	"wtgo/internal/termview"
)

type Window struct {
	menu                   bool
	menuIndex              int
	menuX                  float32
	colors                 palette.Colors
	ui                     chrome
	watch                  *app.DirectoryWatch
	found                  []profile.Found
	CloseWindow            func()
	native                 *app.Window
	startDir               string
	prefs                  *preferences
	explicit               bool
	question               *question
	prompt                 *prompt
	pal                    *paletteState
	about                  *aboutState
	renaming               *renameState
	tabMenu                *tabMenuState
	showFrames             bool
	shownTitle             string
	meter                  frameMeter
	tabs                   pane.Set
	views                  pane.Sessions[*termview.View]
	settings               store.Settings
	settingsData           []byte
	state                  windowState
	stateWritten           time.Time
	profiles               []profile.Profile
	device, defaultProfile profile.Profile
	inv                    app.Invalidator
	room                   layout.Rect
	focus                  pane.ID
	err                    error
	drag                   float32
	relaunch               func() error
	appearanceStop         func()
}

// Open opens a window at its default geometry, which is what tests and an
// embedding caller want; the application's window restores its saved state
// through OpenAt.
func Open(settings store.Settings, args []string) (*Window, error) {
	return openWindow(settings, args, "", false)
}

func OpenAt(settings store.Settings, args []string, dir string) (*Window, error) {
	return openWindow(settings, args, dir, true)
}

func openWindow(settings store.Settings, args []string, dir string, restore bool) (*Window, error) {
	colors := palette.Resolve(settings)
	var state windowState
	if restore {
		state = loadWindowState()
	}
	w := &Window{
		colors:   colors,
		ui:       resolveChrome(settings, colors).withOpacity(opacityOf(settings.BackgroundOpacity)),
		startDir: dir,
		settings: settings,
		explicit: len(args) > 0,
		state:    state,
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
	if err := w.openTab(first); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Window) Config() app.Config {
	config := app.Config{
		Title:          "wt-go",
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: stripHeight,
		ClearColor:     app.Color{},
		Transparent:    true,
		WindowControls: w.captionStyle,
		MinWidth:       320, MinHeight: 180,
		Invalidator:    &w.inv,
		OnCloseRequest: w.requestClose, OnWake: w.wake,
		OnFrameChange: w.frameChanged, OnMaximize: w.maximizedChanged,
		WindowTransparency: func() bool {
			return w.opacity(w.settings.BackgroundOpacity) < 1
		},
		Paint: w.paint, OnKey: w.key, OnShortcut: w.shortcutKey, TextInput: w.text, OnScroll: w.scroll,
	}
	return w.windowConfig(config)
}

func (w *Window) start(p profile.Profile) (pane.ID, error) {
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
	dir := p.Dir
	if dir == "" {
		dir = w.startDir
	}
	if dir == "" {
		dir = w.settings.StartDirectory
	}
	resolvedDir := sys.ExpandPath(sys.StartDir(dir))
	readClipboard := w.settings.ClipboardRead == "allow"
	writeClipboard := w.settings.ClipboardWrite != "deny"
	hooks := terminal.Hooks{
		OnTitle: func() { w.inv.Invalidate() },
		ClipboardRead: func() (string, error) {
			if !readClipboard {
				return "", errors.New("clipboard read denied")
			}
			return app.ClipboardText()
		},
		ClipboardWrite: func(text string) bool {
			return writeClipboard && app.SetClipboardText(text) == nil
		},
	}
	s, err := terminal.StartWith(pty.Options{Path: path, Args: args, Dir: resolvedDir, Env: append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")}, hooks, w.inv.Invalidate)
	if err != nil {
		return 0, err
	}
	view := &termview.View{Session: s, StartDir: resolvedDir}
	w.newView(view)
	return w.views.Add(view), nil
}

func (w *Window) openTab(p profile.Profile) error {
	id, err := w.start(p)
	if err != nil {
		return err
	}
	tab := pane.New(id)
	tab.ProfileName, tab.ProfileID, tab.Color, tab.Icon = p.Name, p.ID, p.Color, p.Icon
	if p.Command == "" && len(p.Args) == 0 {
		tab.Runs = programName(w.device.Command)
	}
	if w.settings.NewTabPosition == "first" {
		w.tabs.Tabs = append([]*pane.Tab{tab}, w.tabs.Tabs...)
		w.tabs.Active = 0
	} else {
		w.tabs.Add(tab)
	}
	w.syncTitle()
	return nil
}

func (w *Window) split(dir layout.Dir) error {
	tab, ok := w.tabs.Front()
	if !ok || w.settings.MaxPanes > 0 && tab.Count() >= w.settings.MaxPanes {
		return nil
	}
	p := w.defaultProfile
	if tab.ProfileID != "" {
		p = profile.Default(w.profiles, tab.ProfileID, w.device)
	}
	id, err := w.start(p)
	if err != nil {
		return err
	}
	if !tab.Split(dir, id) {
		w.views.Take(id).Session.Close()
	}
	return nil
}

func (w *Window) closeTab(i int) {
	w.dismiss()
	tab := w.tabs.Tabs[i]
	w.tabs.Remove(i)
	for _, id := range tab.IDs() {
		w.views.Take(id).Session.Close()
	}
}

func (w *Window) Close() {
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

func (w *Window) active() *termview.View {
	if t, ok := w.tabs.Front(); ok {
		return w.views.Get(t.Focus.ID)
	}
	return nil
}

func (w *Window) text(ctx app.TextInputContext) *app.TextInput {
	if w.about != nil || w.renaming != nil || w.question != nil {
		if w.renaming != nil {
			return w.renameText()
		}
		return nil
	}
	if w.pal != nil {
		return w.paletteText()
	}
	if w.prefs != nil {
		return w.preferencesText(ctx)
	}
	if w.menu {
		return nil
	}
	if w.prompt != nil {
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
	if w.about != nil || w.renaming != nil || w.question != nil {
		return gfx.EventResult{Handled: true}
	}
	if w.pal != nil {
		return w.paletteScroll(e)
	}
	if w.prefs != nil {
		return w.preferencesScroll(e)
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
	e.DeltaY *= w.settings.ScrollMultiplier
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
