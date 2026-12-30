package desktop

import (
	"strings"

	"github.com/vivaui/viva/gfx"

	"wtgo/internal/store"
	"wtgo/internal/sys"
	"wtgo/internal/terminal"
	"wtgo/locales"
)

type question struct {
	title, body, yes string
	accept           func()
}

func (w *Window) ask(q question) {
	w.dismiss()
	w.closeExclusive()
	w.question = &q
	w.inv.Invalidate()
}

func (w *Window) answer(yes bool) {
	q := w.question
	w.question = nil
	if yes && q != nil {
		q.accept()
	}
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
			w.err = s.Text(text, true)
		}
	}})
	return true
}

func (w *Window) requestTab(i int) {
	if len(w.tabs.Tabs) == 1 && w.settings.CloseOnLastTab && w.CloseWindow != nil {
		w.CloseWindow()
		return
	}
	tab := w.tabs.Tabs[i]
	if w.settings.ConfirmClose != store.ConfirmNever {
		procs, err := sys.Processes()
		table := sys.TableOf(procs)
		busy := err != nil
		for _, v := range w.views.All(tab) {
			if v.Session.Ended() {
				continue
			}
			p, ok := table.Proc(v.Session.PID())
			if !ok || table.Activity(sys.ShellProc{Pid: p.Pid, Name: p.Name}) != sys.Idle {
				busy = true
				break
			}
		}
		if w.settings.ConfirmClose.Ask(busy) {
			w.ask(question{locales.ConfirmCloseTabTitle(), tab.ProfileName, locales.Close(), func() {
				if i := w.tabs.Index(tab); i >= 0 {
					w.closeTab(i)
				}
			}})
			return
		}
	}
	w.closeTab(i)
}

func (w *Window) requestClose(allow func()) {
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
	cancel := gfx.Rect{X: x + width - 222, Y: y + height - 52, Width: 96, Height: 34}
	yes := gfx.Rect{X: x + width - 116, Y: y + height - 52, Width: 96, Height: 34}
	if overlayButton(c, t, controlID(101), cancel, locales.Cancel(), false, false) {
		w.answer(false)
		c.RequestFrame()
		return
	}
	if overlayButton(c, t, controlID(102), yes, q.yes, true, false) {
		w.answer(true)
		c.RequestFrame()
	}
}
