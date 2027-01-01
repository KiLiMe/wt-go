package app

import (
	"fmt"
	"io"
	"log"
	"os"
	"runtime/debug"
	"strings"

	"github.com/egoist/mygo"
	mygoi18n "github.com/egoist/mygo/i18n"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	myui "github.com/egoist/mygo/ui"

	"vivaterm/internal/cli"
	"vivaterm/internal/fault"
	"vivaterm/internal/i18n"
	"vivaterm/internal/sys"
	"vivaterm/legacy/internal/theme"
	"vivaterm/legacy/internal/ui"
	"vivaterm/locales"
)

// Run opens the window and runs until it closes.
func Run() (err error) {
	// The command line: the commands that answer without a window (`wt-go diag`,
	// `wt-go mcp`), and -d, which says where the window's new tabs start.
	command := cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	if command.Handled {
		if command.Code != 0 {
			os.Exit(command.Code)
		}
		return nil
	}
	// A portable copy keeps mygo's own file beside the settings rather than
	// under the application data directory: the language the window was last
	// told to speak is one more thing the folder a person unzipped holds
	// (ADR-83). An installed copy is left to mygo's default.
	if dir := sys.PortableConfigDir(); dir != "" {
		mygo.App.SetPath(mygo.PathUserData, dir)
	}
	// Before the first terminal: the plugin reads MYGO_CONPTY once, when it
	// makes one, so a ConPTY that arrives later would be the one the window
	// never uses.
	sys.UseBundledConPTY()
	// A window started from Explorer has no console: what it says goes to
	// wt-go.log as well, so that `wt-go diag` can read it back later.
	if f, ferr := sys.OpenLog(); ferr == nil {
		// The file comes first: a window started from Explorer has no console,
		// and writing to one that is not there must not lose the line.
		log.SetOutput(io.MultiWriter(f, console{os.Stderr}))
	}
	defer func() {
		if r := recover(); r != nil {
			reportCrash(r)
			panic(r)
		}
	}()
	if err := sys.HoldChildren(); err != nil {
		log.Printf("wt-go: %v", err)
	}
	// After the log, so that a profile server that cannot listen says so where
	// `wt-go diag` reads it.
	serveProfile()
	mygo.App.WhenReady(func() {
		// Before the first layout: a glyph drawn after it is already the wrong
		// color, and the fix only reaches glyphs drawn later.
		if !sys.FixTextColor() {
			log.Print(fault.Line(fault.NoFontconfig, ""))
		}
		a := newApp(command.StartDir)
		a.appearance()
		// Before the window: the store is read when the first window with a
		// StateKey is created, and the window opens at the geometry it holds.
		mygo.App.SetWindowStateStore(windowState{})
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         "wt-go",
			Width:         960,
			Height:        600,
			MinWidth:      int(ui.MinWindowWidth),
			MinHeight:     int(ui.MinWindowHeight),
			TitleBarStyle: titleBarStyle(),
			// The window's own buttons keep the height of a strip that is
			// maximized: the strip grows above the tabs, not around the
			// buttons the window draws over it.
			TitleBarHeight:    ui.TabHeight,
			HideWindowButtons: hideWindowButtons(),
			StateKey:          "main",
			BackgroundColor:   theme.Hex(a.background()),
			Opacity:           opacity(a.settings.BackgroundOpacity),
			Content:           myui.View(a.view),
		})
		a.win.OnClosed(a.onClosed)
		a.win.OnClose(a.onClose)
		a.watchWindowButtons()
		a.openFirst()
		if a.settingsNote() != "" {
			a.OpenSettings()
		}
		go a.watch(a.watchStop)
	})
	return mygo.App.Run()
}

// faultCode is the code a settings error answers for: a field out of range
// is a different fix from a file that is not JSON at all.
func faultCode(err error) fault.Code {
	if strings.Contains(err.Error(), " must be ") {
		return fault.BadField
	}
	return fault.BadSettings
}

// reportCrash writes what stopped the program next to the settings, so that a
// window that goes away leaves something to read.
func reportCrash(r any) {
	path, err := sys.WriteCrashLog(fmt.Sprint(r), debug.Stack())
	if err != nil {
		log.Printf("wt-go: stopped: %v (%v)", r, err)
		return
	}
	log.Printf("wt-go: stopped: %v (written to %s)", r, path)
}

// locale makes the window say its messages in the language the settings name,
// "" for the system's. A file written by hand may hold a tag that names no
// language, which MyGo panics on: the window shows the system's instead of
// refusing to start.
func locale(tag string) {
	if !i18n.Valid(tag) {
		tag = ""
	}
	mygo.App.SetLanguages(locales.Catalog.Languages()...)
	mygo.App.SetLocale(tag)
	locales.SetLocale(mygoi18n.Locale())
}

// onClosed closes the terminals the window was showing.
func (a *App) onClosed() {
	a.closed = true
	if a.watchStop != nil {
		close(a.watchStop)
		a.watchStop = nil
	}
	for _, tab := range a.panes.Tabs {
		a.closeTerminals(tab)
	}
	a.panes.Tabs = nil
	a.settingsTab = nil
}
