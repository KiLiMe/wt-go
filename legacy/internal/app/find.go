package app

import (
	"github.com/egoist/mygo/plugins/terminal"

	"vivaterm/internal/pane"
	"vivaterm/legacy/internal/ui"
)

// OpenFind asks the terminal in front for text. Whatever other overlay was
// open goes: the bar takes the keys the pane would have taken, which an
// overlay that already holds them would not leave to it.
func (a *App) OpenFind() {
	if a.find != nil {
		return
	}
	if a.focusedTerm() == nil {
		return
	}
	a.openOverlay(overlayFind)
	a.redraw()
}

// Find searches the terminal the bar bound for text, as the bar is typed in.
func (a *App) Find(text string) {
	if term := a.searchTarget(); term != nil {
		term.Search(text)
	}
}

// FindNext picks the match after the one selected.
func (a *App) FindNext() {
	if term := a.searchTarget(); term != nil {
		term.SearchNext()
	}
}

// FindPrevious picks the match before the one selected.
func (a *App) FindPrevious() {
	if term := a.searchTarget(); term != nil {
		term.SearchPrevious()
	}
}

// EndFind closes the bar, and stops the search that selected matches.
func (a *App) EndFind() {
	if a.find == nil {
		return
	}
	a.closeOverlay(overlayFind)
	a.redraw()
}

// endSearch stops the search the bar started, which may be on a pane the tab in
// front no longer shows.
func (a *App) endSearch() {
	if a.findPane == nil {
		return
	}
	if a.sessions.Get(a.findPane.ID) != nil {
		a.sessions.Get(a.findPane.ID).EndSearch()
	}
	a.findPane = nil
}

// searchTarget is the terminal the bar searches: the one it bound, or the one
// in front while it has bound none. It does not rebind: findState does, so the
// search stays on the tab the bar was opened on.
func (a *App) searchTarget() *terminal.Terminal {
	if a.findPane != nil {
		return a.sessions.Get(a.findPane.ID)
	}
	return a.focusedTerm()
}

// findState is the find bar as the window draws it, with what the terminal in
// front says of the matches.
func (a *App) findState() *ui.Find {
	if a.find == nil {
		return nil
	}
	node := a.focusedPane()
	if node == nil {
		// The tab in front is not a terminal, as the settings: the bar
		// has nothing to search, and the search it started goes. It is the
		// bar that goes even when another overlay opened over it: a bar
		// with nothing to search is not one to come back to.
		a.find = nil
		a.endSearch()
		return nil
	}
	if node != a.findPane {
		// The bar follows the tab in front, and stops the search it
		// started on the pane it left.
		a.endSearch()
		a.findPane = node
	}
	a.find.Pane = node
	a.find.PaneTitle = a.sessions.Get(node.ID).Title()
	a.find.Status = a.sessions.Get(node.ID).SearchStatus()
	return a.find
}

// focusedPane is the pane the keys go to: the focused pane of the tab in
// front, nil while that tab holds none.
func (a *App) focusedPane() *pane.Node {
	tab, ok := a.panes.Front()
	if !ok || tab.Focus == nil {
		return nil
	}
	return tab.Focus
}

// focusedTerm is the terminal the keys go to: the focused pane of the tab in
// front, nil while that tab holds none.
func (a *App) focusedTerm() *terminal.Terminal {
	if node := a.focusedPane(); node != nil {
		return a.sessions.Get(node.ID)
	}
	return nil
}
