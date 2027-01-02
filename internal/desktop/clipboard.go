package desktop

import (
	"strings"
	"sync"

	"github.com/vivaui/viva/app"

	"vivaterm/internal/pane"
	"vivaterm/internal/terminal"
	"vivaterm/locales"
)

// presentClipboardPrompt shows the oldest pending clipboard read for the
// active terminal, one prompt at a time. Reads are queued in the terminal
// session in arrival order, which preserves OSC 52 reply order. The prompt
// waits while another overlay or the settings tab holds the window, and the
// terminal behind it keeps rendering.
func (w *Window) presentClipboardPrompt() {
	// A prompt whose program exited or whose read was answered elsewhere is
	// stale: drop it so it cannot hold the keyboard over a dead session.
	if w.question != nil && w.questionClipboard != nil {
		if w.questionClipboard.Ended() || w.questionClipboard.PendingClipboardCount() == 0 {
			w.clearQuestion()
		}
	}
	if w.question != nil || w.pal != nil || w.tabsList != nil || w.about != nil || w.renaming != nil ||
		w.menu || w.winMenu != nil || w.tabMenu != nil || w.termMenu != nil || w.showingSettings() {
		return
	}
	v := w.active()
	if v == nil || v.Session == nil {
		return
	}
	prompt, ok := v.Session.PendingClipboard()
	if !ok {
		return
	}
	s := v.Session
	w.askClipboard(question{
		title:  locales.ClipboardReadTitle(),
		body:   clipboardPreview(prompt),
		yes:    locales.Allow(),
		accept: func() { s.AnswerClipboard(true) },
	}, locales.ClipboardReadDeny(), func() { s.AnswerClipboard(false) }, s)
}

// clipboardPreview is what the clipboard prompt shows: one line of the text a
// program would read, the requested MIME types when there is no text, or that
// the clipboard is empty.
func clipboardPreview(prompt terminal.ClipboardPrompt) string {
	if prompt.Text != "" {
		one := strings.Map(func(r rune) rune {
			switch r {
			case '\n', '\r', '\t':
				return ' '
			}
			return r
		}, prompt.Text)
		if runes := []rune(one); len(runes) > 200 {
			return string(runes[:200]) + "…"
		}
		return one
	}
	if len(prompt.Mimes) > 0 {
		return strings.Join(prompt.Mimes, " ")
	}
	return locales.ClipboardReadEmpty()
}

// cancelClipboardQuestion drops a clipboard prompt whose asking session is on
// a tab being closed. The session clears its own queue, so no reply is needed;
// the window must not keep a prompt for a terminal that no longer exists.
func (w *Window) cancelClipboardQuestion(tab *pane.Tab) {
	if w.question == nil || w.questionClipboard == nil || tab == nil {
		return
	}
	for _, id := range tab.IDs() {
		if v := w.views.Get(id); v != nil && v.Session == w.questionClipboard {
			w.clearQuestion()
			return
		}
	}
}

// readClipboardAsync reads the clipboard on a worker goroutine and hands the
// result to the window thread through Viva's Delivery. Viva's native
// ClipboardTextAsync calls its synchronous reader on the calling thread, so
// the goroutine only wraps that call; on Linux GTK and macOS AppKit the Viva
// read itself dispatches back to the main thread and waits. Tests may replace
// the reader through Window.clipboardReader.
func (w *Window) readClipboardAsync(done func(string, error)) {
	w.readClipboardAsyncDrop(done, nil)
}

// readClipboardAsyncDrop is readClipboardAsync with a fallback run when the
// result cannot be handed to the window loop (Post returns false): no update
// is left pending, and callers can discard their own pending state.
func (w *Window) readClipboardAsyncDrop(done func(string, error), dropped func()) {
	w.clipboardMu.Lock()
	w.clipboardSeq++
	seq := w.clipboardSeq
	w.clipboardMu.Unlock()
	reader := w.clipboardReader
	if reader == nil {
		reader = func(cb func(string, error)) {
			if err := app.ClipboardTextAsync(cb); err != nil {
				cb("", err)
			}
		}
	}
	go func() {
		var once sync.Once
		deliver := func(text string, err error) {
			once.Do(func() {
				posted := w.delivery.Post(func() {
					w.clipboardMu.Lock()
					if seq > w.clipboardApplied {
						w.clipboardApplied = seq
						w.clipboardKnown = true
						w.clipboardHasText = err == nil && text != ""
					}
					w.clipboardMu.Unlock()
					done(text, err)
					w.inv.Invalidate()
				})
				if !posted && dropped != nil {
					dropped()
				}
			})
		}
		reader(deliver)
	}()
}

// setClipboardText writes the ordinary clipboard and keeps the cached
// non-empty state the terminal menu uses for its first frame in sync. The
// monotonic sequence also keeps an older in-flight read from overwriting it.
func (w *Window) setClipboardText(text string) error {
	err := app.SetClipboardText(text)
	if err == nil {
		w.clipboardMu.Lock()
		w.clipboardSeq++
		w.clipboardApplied = w.clipboardSeq
		w.clipboardKnown = true
		w.clipboardHasText = text != ""
		w.clipboardMu.Unlock()
	}
	return err
}

// clipboardCache reports the last known clipboard state for the menu's first
// frame. The worker never writes it without clipboardMu.
func (w *Window) clipboardCache() (known, hasText bool) {
	w.clipboardMu.Lock()
	defer w.clipboardMu.Unlock()
	return w.clipboardKnown, w.clipboardHasText
}

// cancelClipboardSession drops a program's clipboard prompt when the pane or
// session holding it is closed.
func (w *Window) cancelClipboardSession(s *terminal.Session) {
	if s == nil {
		return
	}
	if w.question != nil && w.questionClipboard == s {
		w.clearQuestion()
	}
}

// beginPaste records a paste request for s and returns its token.
func (w *Window) beginPaste(s *terminal.Session) uint64 {
	w.pasteMu.Lock()
	defer w.pasteMu.Unlock()
	if w.pastePending == nil {
		w.pastePending = make(map[*terminal.Session]uint64)
	}
	w.pasteSeq++
	token := w.pasteSeq
	w.pastePending[s] = token
	return token
}

// takePaste reports whether token is still the pending paste for s and clears
// it. A superseded, cancelled or closed-context request returns false.
func (w *Window) takePaste(s *terminal.Session, token uint64) bool {
	w.pasteMu.Lock()
	defer w.pasteMu.Unlock()
	if w.pastePending[s] != token {
		return false
	}
	delete(w.pastePending, s)
	return true
}

// dropPaste clears token only if it is still the pending paste for s.
func (w *Window) dropPaste(s *terminal.Session, token uint64) {
	w.pasteMu.Lock()
	defer w.pasteMu.Unlock()
	if w.pastePending[s] == token {
		delete(w.pastePending, s)
	}
}

// cancelPendingPastes invalidates every pending paste, as when the active tab
// or pane changes so a read finishing later cannot paste into an old context.
func (w *Window) cancelPendingPastes() {
	w.pasteMu.Lock()
	clear(w.pastePending)
	w.pasteMu.Unlock()
	if w.question != nil && w.questionPaste != nil {
		w.clearQuestion()
	}
}

// forgetSessionClipboard drops paste work aimed at a closing session so a
// background read finishing later cannot touch a closed or freed terminal.
func (w *Window) forgetSessionClipboard(s *terminal.Session) {
	if s == nil {
		return
	}
	w.pasteMu.Lock()
	delete(w.pastePending, s)
	w.pasteMu.Unlock()
}

// hasSession reports whether s still belongs to a view in this window.
func (w *Window) hasSession(s *terminal.Session) bool {
	if s == nil {
		return false
	}
	for _, tab := range w.tabs.Tabs {
		for _, v := range w.views.All(tab) {
			if v != nil && v.Session == s {
				return true
			}
		}
	}
	return false
}
