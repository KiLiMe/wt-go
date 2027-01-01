package desktop

import (
	"log"
	"strings"

	"vivaterm/internal/fault"
	"vivaterm/internal/pane"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/internal/termview"
	"vivaterm/locales"
)

// tabActivity is what a tab does, from one snapshot of the process list,
// together with the programs that would be ended by closing it.
type tabActivity struct {
	act      sys.Activity
	programs []string
}

// processList is the machine's process list as one closing question sees it:
// indexed once so several tabs share one walk, and whether it could be read.
type processList struct {
	table *sys.Table
	known bool
}

func (w *Window) processList() processList {
	procs, err := sys.Processes()
	if err != nil {
		log.Printf("vivaterm: %s", fault.Line(fault.NoProcessList, err.Error()))
		return processList{}
	}
	return processList{table: sys.TableOf(procs), known: true}
}

// activity is what a tab runs, as the processes under its shells say. The
// settings tab runs nothing; a shell that ended runs nothing; a tab whose
// shell process the window cannot read is unknown rather than guessed.
func (w *Window) activity(tab *pane.Tab, list processList) tabActivity {
	if tab == nil || w.isSettingsTab(tab) {
		return tabActivity{}
	}
	var live []*termview.View
	for _, v := range w.views.All(tab) {
		if v == nil || v.Session == nil || v.Session.Ended() {
			continue
		}
		live = append(live, v)
	}
	if len(live) == 0 {
		return tabActivity{}
	}
	if !list.known {
		return tabActivity{act: sys.Unknown}
	}
	out := tabActivity{}
	for _, v := range live {
		p, ok := list.table.Proc(v.Session.PID())
		if !ok {
			out.act = sys.Unknown
			continue
		}
		shell := sys.ShellProc{Pid: p.Pid, Name: p.Name}
		switch list.table.Activity(shell) {
		case sys.Busy:
			out.act = sys.Busy
			out.programs = append(out.programs, list.table.Programs(shell)...)
		case sys.Unknown:
			if out.act == sys.Idle {
				out.act = sys.Unknown
			}
		}
	}
	if out.act != sys.Busy {
		out.programs = nil
	}
	return out
}

// othersActivity is one answer for all tabs but keep: a running program
// outranks a tab the window cannot speak for.
func (w *Window) othersActivity(keep *pane.Tab, list processList) tabActivity {
	out := tabActivity{}
	seen := map[string]bool{}
	for _, tab := range w.tabs.Tabs {
		if tab == keep {
			continue
		}
		act := w.activity(tab, list)
		if act.act == sys.Busy {
			out.act = sys.Busy
			for _, name := range act.programs {
				if !seen[name] {
					seen[name] = true
					out.programs = append(out.programs, name)
				}
			}
			continue
		}
		if act.act == sys.Unknown && out.act == sys.Idle {
			out.act = sys.Unknown
		}
	}
	if out.act != sys.Busy {
		out.programs = nil
	}
	return out
}

// asksClose reports whether the settings ask before a tab that does act
// closes.
func (w *Window) asksClose(act tabActivity) bool {
	return w.settings.ConfirmClose.Ask(act.act != sys.Idle)
}

// neverAsksClose reports whether the settings ask nothing before any tab
// closes, which spares the process scan.
func (w *Window) neverAsksClose() bool {
	return w.settings.ConfirmClose == store.ConfirmNever
}

type closeTexts struct {
	running func() string
	unsure  func() string
	always  func() string
}

var (
	closeTabTexts = closeTexts{
		running: locales.TabRunningText,
		unsure:  locales.TabUnsureText,
		always:  locales.TabAlwaysText,
	}
	closeOthersTexts = closeTexts{
		running: locales.OthersRunningText,
		unsure:  locales.OthersUnsureText,
		always:  locales.OthersAlwaysText,
	}
)

// closeText is what a closing question says: what still runs, what the window
// cannot tell, or what closing ends when the settings ask about every tab.
func (w *Window) closeText(act tabActivity, texts closeTexts) string {
	switch {
	case w.settings.ConfirmClose == store.ConfirmAlways:
		return texts.always()
	case act.act == sys.Unknown:
		return texts.unsure()
	case len(act.programs) > 0:
		return locales.CloseRunning(strings.Join(act.programs, ", "))
	}
	return texts.running()
}
