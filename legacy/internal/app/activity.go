package app

import (
	"log"

	"github.com/egoist/mygo/plugins/terminal"

	"vivaterm/internal/fault"
	"vivaterm/internal/pane"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
)

// Boundary: what a tab is doing, from one snapshot of the process list -- the
// question the window asks before it closes anything.

// asksClose reports whether the settings ask before a tab that does act closes.
func (a *App) asksClose(act tabActivity) bool {
	return a.settings.ConfirmClose.Ask(act.act != sys.Idle)
}

// neverAsksClose reports whether the settings ask nothing before a tab closes.
// The question every other answer costs is a scan of the process table, so it
// is not asked at all when the settings have already said no.
func (a *App) neverAsksClose() bool {
	return a.settings.ConfirmClose == store.ConfirmNever
}

// tabActivity is what a tab does: whether it runs something, and what that is,
// so that the question the window asks can name it.
type tabActivity struct {
	act      sys.Activity
	programs []string
}

// processList is the machine's process list as one question sees it: the
// processes, indexed once so that the shells of the question share one walk of
// them, and whether the list could be read at all. A question that covers
// several tabs reads it once, because a scan of the process table costs
// milliseconds per call.
type processList struct {
	table *sys.Table
	known bool
}

// processList reads the machine's processes, and says so in the log when it
// cannot: the answer to a question about a tab is then that the window cannot
// speak for it.
func (a *App) processList() processList {
	procs, err := sys.Processes()
	if err != nil {
		log.Printf("wt-go: %s", fault.Line(fault.NoProcessList, err.Error()))
		return processList{}
	}
	return processList{table: sys.TableOf(procs), known: true}
}

// activity is what a tab does, as the processes of the shells it runs say. A
// shell that ended runs nothing, and neither does the console the pty runs
// behind. A shell the window did not learn is one it cannot speak for, and
// saying so beats guessing either way.
func (a *App) activity(tab *pane.Tab, list processList) tabActivity {
	var live []*terminal.Terminal
	for _, term := range a.sessions.All(tab) {
		select {
		case <-term.Done():
		default:
			live = append(live, term)
		}
	}
	if len(live) == 0 {
		return tabActivity{}
	}
	if !list.known {
		return tabActivity{act: sys.Unknown}
	}
	out := tabActivity{}
	for _, term := range live {
		shell, ok := a.shells[term]
		if !ok {
			log.Printf("wt-go: %s", fault.Line(fault.UnknownShell, "a tab has no shell process"))
			out.act = sys.Unknown
			continue
		}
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
