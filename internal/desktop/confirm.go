package desktop

import (
	"strings"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal"
	"vivaterm/locales"
)

// question is a modal yes/no dialog. The width of the struct is kept as the
// historical four fields: callers build it positionally, and the clipboard
// prompt's reject action and session live on Window beside it.
type question struct {
	title, body, yes string
	accept           func()
}

func (w *Window) ask(q question) {
	w.dismiss()
	w.closeExclusive()
	w.clearHeldKeys()
	w.questionSerial++
	w.question = &q
	w.inv.Invalidate()
}

// askClipboard is ask with a deny label and reject action, used by the
// clipboard read prompt. Escape and Cancel both run reject.
func (w *Window) askClipboard(q question, no string, reject func(), s *terminal.Session) {
	w.dismiss()
	w.closeExclusive()
	w.clearHeldKeys()
	w.questionSerial++
	w.question = &q
	w.questionNo = no
	w.questionReject = reject
	w.questionClipboard = s
	w.inv.Invalidate()
}

func (w *Window) clearQuestion() {
	w.question = nil
	w.focus = 0
	w.questionNo = ""
	w.questionReject = nil
	w.questionClipboard = nil
	w.questionPaste = nil
}

func (w *Window) answer(yes bool) {
	q := w.question
	reject := w.questionReject
	w.clearQuestion()
	if q != nil {
		if yes {
			if q.accept != nil {
				q.accept()
			}
		} else if reject != nil {
			reject()
		}
	}
	w.presentClipboardPrompt()
	w.inv.Invalidate()
}

func (w *Window) guardPaste(s *terminal.Session, text string) bool {
	if w.question != nil {
		return true
	}
	if !w.settings.PasteMultilineConfirm {
		return false
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	n := strings.Count(strings.TrimRight(normalized, "\n"), "\n") + 1
	if n < 2 {
		return false
	}
	w.ask(question{locales.ConfirmPasteTitle(), locales.ConfirmPasteText(n), locales.Paste(), func() {
		if v := w.active(); v != nil && v.Session == s {
			w.setError(s.Text(text, true))
		}
	}})
	w.questionPaste = s
	return true
}

func (w *Window) requestTab(i int) {
	if i < 0 || i >= len(w.tabs.Tabs) {
		return
	}
	tab := w.tabs.Tabs[i]
	closeNow := func() {
		j := w.tabs.Index(tab)
		if j < 0 {
			return
		}
		last := len(w.tabs.Tabs) == 1 && w.settings.CloseOnLastTab && w.CloseWindow != nil
		if !w.isSettingsTab(tab) && last {
			w.CloseWindow()
			return
		}
		// A settings tab drops the draft before the last-tab window close, so
		// the window close does not ask about the same draft a second time.
		w.closeTab(j)
		if last {
			w.CloseWindow()
		}
	}
	// Closing the settings tab drops a draft that was never written; ask
	// before dropping it, as the legacy window did.
	if w.isSettingsTab(tab) && w.prefsDirty() {
		w.ask(question{locales.ConfirmCloseSettingsTitle(), locales.ConfirmCloseSettingsText(), locales.Close(), closeNow})
		return
	}
	if !w.neverAsksClose() {
		list := w.processList()
		act := w.activity(tab, list)
		if w.asksClose(act) {
			w.ask(question{locales.ConfirmCloseTabTitle(), w.closeText(act, closeTabTexts), locales.Close(), closeNow})
			return
		}
	}
	closeNow()
}

func (w *Window) requestClose(allow func()) {
	// Closing the window while the settings tab holds an unsaved draft keeps
	// the window open to ask, even when the tab count alone would not ask.
	// The draft is dropped only after the answer is yes, so cancelling keeps
	// it for the next save.
	if w.prefsDirty() {
		w.ask(question{locales.ConfirmCloseSettingsTitle(), locales.ConfirmCloseSettingsText(), locales.Close(), func() {
			w.discard()
			allow()
		}})
		return
	}
	w.confirmWindowClose(allow)
}

func (w *Window) confirmWindowClose(allow func()) {
	if w.settings.ConfirmCloseWindow && len(w.tabs.Tabs) > 1 {
		w.ask(question{locales.ConfirmCloseWindowTitle(), locales.ConfirmCloseWindowText(len(w.tabs.Tabs)), locales.Close(), allow})
		return
	}
	allow()
}

func (w *Window) drawQuestion(c *gfx.Canvas, size gfx.Size) {
	q := w.question
	t := w.chrome()
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	screen := gfx.Rect{Width: size.Width, Height: size.Height}
	c.Fill(screen, gfx.RGBA(0, 0, 0, .56))
	c.HitWithOptions(controlID(100), screen, q.title, gfx.HitOptions{SkipFocus: true, Backdrop: true})
	width := min(size.Width-24, float32(460))
	height := float32(164)
	x, y := (size.Width-width)/2, (size.Height-height)/2
	box := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	c.Rounded(box, 10, t.card)
	c.RoundedBorder(box, 10, 1, t.border, t.card)
	c.Label(q.title, gfx.Rect{X: x + 20, Y: y + 16, Width: width - 40, Height: 28}, gfx.TextStyle{Size: 16, Weight: 600, Color: t.text})
	c.LabelOrEllipsis(q.body, gfx.Rect{X: x + 20, Y: y + 50, Width: width - 40, Height: 36}, gfx.TextStyle{Size: 13, Color: t.text})
	no := w.questionNo
	if no == "" {
		no = locales.Cancel()
	}
	cancel := gfx.Rect{X: x + width - 222, Y: y + height - 52, Width: 96, Height: 34}
	yes := gfx.Rect{X: x + width - 116, Y: y + height - 52, Width: 96, Height: 34}
	if overlayButton(c, t, controlID(101), cancel, no, false, false) {
		w.answer(false)
		c.RequestFrame()
		return
	}
	if overlayButton(c, t, controlID(102), yes, q.yes, true, false) {
		w.answer(true)
		c.RequestFrame()
	}
}
