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

func (w *Window) ask(q question) { w.dismiss(); w.question = &q; w.inv.Invalidate() }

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
	c.PushLayer(2)
	defer c.PopLayer()
	screen := gfx.Rect{Width: size.Width, Height: size.Height}
	c.Fill(screen, gfx.RGBA(0, 0, 0, .56))
	c.HitWithOptions(controlID(100), screen, q.title, gfx.HitOptions{SkipFocus: true})
	width := min(size.Width-24, float32(460))
	x, y := (size.Width-width)/2, (size.Height-148)/2
	c.Rounded(gfx.Rect{X: x, Y: y, Width: width, Height: 148}, 10, gfx.RGB24(0x303541))
	c.Label(q.title, gfx.Rect{X: x + 20, Y: y + 14, Width: width - 40, Height: 30}, gfx.TextStyle{Size: 16, Weight: 600, Color: gfx.RGB24(0xffffff)})
	c.Label(q.body, gfx.Rect{X: x + 20, Y: y + 46, Width: width - 40, Height: 36}, gfx.TextStyle{Size: 13, Color: gfx.RGB24(0xd9e0ec)})
	for i, title := range []string{locales.Cancel(), q.yes} {
		r := gfx.Rect{X: x + width - 222 + float32(i)*104, Y: y + 96, Width: 96, Height: 34}
		if i == 1 {
			c.Rounded(r, 5, gfx.RGB24(0x326b9e))
		}
		if button(c, controlID(101+i), r, title, title) {
			w.answer(i == 1)
			c.RequestFrame()
			return
		}
	}
}
