package desktop

import (
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"vivaterm/internal/pane"
	"vivaterm/internal/termview"
	"vivaterm/locales"
)

// tabName is what the strip calls a tab: its manual name, else the title the
// shell set unless that title is the path of the shell, else its profile,
// else the program, else the shell it started.
func (w *Window) tabName(tab *pane.Tab) string {
	if tab == nil {
		return "vivaterm"
	}
	if w.isSettingsTab(tab) {
		return locales.Settings()
	}
	var v *termview.View
	if n := tab.First(); n != nil {
		v = w.views.Get(n.ID)
	}
	if w.settings.TitleFromActiveTerminal && tab.Focus != nil {
		v = w.views.Get(tab.Focus.ID)
	}
	title := ""
	if v != nil && v.Session != nil {
		title = v.Session.Title()
	}
	name := tabLabel(tab.Name, title, tab.ProfileName, tab.Runs)
	if v != nil && v.Session != nil && v.Session.Ended() {
		name += " - " + locales.TabExited()
		if code, ok := v.Session.ExitCode(); ok {
			name += " (" + strconv.Itoa(code) + ")"
		}
	}
	return name
}

func (w *Window) currentTitle() string {
	if tab, ok := w.tabs.Front(); ok {
		return w.tabName(tab)
	}
	return "vivaterm"
}

func (w *Window) syncTitle() {
	if w.native == nil {
		return
	}
	title := w.currentTitle()
	if title == w.shownTitle {
		return
	}
	w.shownTitle = title
	_ = w.native.SetTitle(title)
}

func tabLabel(name, title, profileName, runs string) string {
	switch {
	case name != "":
		return name
	case title != "" && !isProgramPath(title):
		return title
	case profileName != "":
		return profileName
	case programName(title) != "":
		return programName(title)
	case runs != "":
		return runs
	default:
		return locales.SystemProfile()
	}
}

func programName(p string) string {
	if p == "" {
		return ""
	}
	base := path.Base(strings.ReplaceAll(p, "\\", "/"))
	base = strings.TrimSuffix(base, ".exe")
	base = strings.TrimSuffix(base, ".EXE")
	if base == "." || base == "/" {
		return ""
	}
	return base
}

func isProgramPath(s string) bool {
	if filepath.VolumeName(s) != "" {
		return true
	}
	if strings.HasPrefix(s, "\\") || strings.HasPrefix(s, "/") {
		return true
	}
	return strings.HasSuffix(strings.ToLower(s), ".exe")
}

// commandFor is the program a profile runs, for the mark a tab guesses.
func (w *Window) commandFor(id string) string {
	for _, p := range w.profiles {
		if p.ID == id {
			return p.Command
		}
	}
	return ""
}
