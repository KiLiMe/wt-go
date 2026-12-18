// Package desktop owns the Viva window, its tabs and their terminal sessions.
package desktop

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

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
	watch                  *app.DirectoryWatch
	found                  []profile.Found
	CloseWindow            func()
	startDir               string
	prefs                  *preferences
	explicit               bool
	question               *question
	prompt                 *prompt
	tabs                   pane.Set
	views                  pane.Sessions[*termview.View]
	settings               store.Settings
	profiles               []profile.Profile
	device, defaultProfile profile.Profile
	inv                    app.Invalidator
	room                   layout.Rect
	focus                  pane.ID
	err                    error
	drag                   float32
}

func Open(settings store.Settings, args []string) (*Window, error) {
	return OpenAt(settings, args, "")
}

func OpenAt(settings store.Settings, args []string, dir string) (*Window, error) {
	w := &Window{colors: palette.Resolve(settings), startDir: dir, settings: settings, explicit: len(args) > 0}
	language(settings.Language)
	var found []profile.Found
	for _, sh := range sys.Discover() {
		found = append(found, profile.Found{ID: sh.ID, Command: sh.Command, Args: sh.Args})
	}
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
	return app.Config{Title: "wt-go",
		WindowMode: app.WindowCustomTitlebar, TitlebarHeight: stripHeight, ClearColor: app.Color{Alpha: 1}, WindowControls: w.captionStyle,
		Width: 960, Height: 600, MinWidth: 320, MinHeight: 180,
		Invalidator:    &w.inv,
		OnCloseRequest: w.requestClose, OnWake: w.wake,
		Paint: w.paint, OnKey: w.key, TextInput: w.text, OnScroll: w.scroll,
	}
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
	s, err := terminal.Start(pty.Options{Path: path, Args: args, Dir: sys.ExpandPath(sys.StartDir(dir)), Env: append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")}, w.inv.Invalidate)
	if err != nil {
		return 0, err
	}
	view := &termview.View{Session: s}
	configureView(view, w.settings, w.colors)
	return w.views.Add(view), nil
}

func (w *Window) openTab(p profile.Profile) error {
	id, err := w.start(p)
	if err != nil {
		return err
	}
	tab := pane.New(id)
	tab.ProfileName = p.Name
	tab.ProfileID = p.ID
	w.tabs.Add(tab)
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
	if w.watch != nil {
		w.watch.Close()
		w.watch = nil
	}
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
	if w.menu || w.question != nil || w.prefs != nil {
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
	if w.question != nil {
		return gfx.EventResult{Handled: true}
	}
	if w.menu || w.prefs != nil {
		if e.DeltaY == 0 {
			return gfx.EventResult{Handled: true}
		}
		d := 1
		if e.DeltaY < 0 {
			d = -1
		}
		if w.menu {
			w.menuIndex = max(0, min(len(w.choices())-1, w.menuIndex+d))
		} else {
			w.prefs.selected = max(0, min(settingCount-1, w.prefs.selected+d))
		}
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
