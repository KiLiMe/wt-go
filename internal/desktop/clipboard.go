package desktop

import (
	"strings"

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
		w.menu || w.tabMenu != nil || w.termMenu != nil || w.showingSettings() {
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
