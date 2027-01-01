package desktop

import (
	"fmt"
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/locales"
)

// frameWindow is how many frames the readout averages over: a few seconds at
// a desktop rate, enough for one slow frame to show.
const frameWindow = 240

type frameMeter struct {
	last  time.Time
	times [frameWindow]time.Duration
	next  int
	count int
}

func (m *frameMeter) tick(now time.Time) {
	if !m.last.IsZero() {
		m.times[m.next] = now.Sub(m.last)
		m.next = (m.next + 1) % frameWindow
		if m.count < frameWindow {
			m.count++
		}
	}
	m.last = now
}

type frameRate struct {
	average, lowest float64
	longest         time.Duration
	count           int
}

func (m *frameMeter) frames() *frameRate {
	if m.count == 0 {
		return nil
	}
	return rate(m.times[:m.count])
}

func rate(times []time.Duration) *frameRate {
	var sum, longest time.Duration
	var n int
	for _, d := range times {
		if d <= 0 {
			continue
		}
		n++
		sum += d
		if d > longest {
			longest = d
		}
	}
	if n == 0 {
		return nil
	}
	average := sum / time.Duration(n)
	return &frameRate{
		average: seconds(average),
		lowest:  seconds(longest),
		longest: longest,
		count:   n,
	}
}

func seconds(d time.Duration) float64 {
	if d <= 0 {
		return 0
	}
	return float64(time.Second) / float64(d)
}

const (
	framesWidth  = 150
	framesHeight = 74
	framesMargin = 12
)

func (w *Window) drawFrames(c *gfx.Canvas, size gfx.Size) {
	f := w.meter.frames()
	if !w.showFrames || f == nil {
		return
	}
	t := w.chrome()
	c.PushLayer(layOverlayCard)
	defer c.PopLayer()
	left := max(size.Width-framesWidth-framesMargin, 0)
	top := max(size.Height-framesHeight-framesMargin, stripHeight+framesMargin)
	box := gfx.Rect{X: left, Y: top, Width: framesWidth, Height: framesHeight}
	c.Rounded(box, 8, t.surface)
	c.RoundedBorder(box, 8, 1, t.border, t.surface)
	rows := []struct{ what, value string }{
		{locales.FramesAverage(), fmt.Sprintf("%.0f fps", max(f.average, 0))},
		{locales.FramesLowest(), fmt.Sprintf("%.0f fps", max(f.lowest, 0))},
		{locales.FramesLongest(), fmt.Sprintf("%.1f ms", float64(f.longest)/float64(time.Millisecond))},
	}
	for i, row := range rows {
		y := box.Y + 8 + float32(i)*20
		c.Label(row.what, gfx.Rect{X: box.X + 10, Y: y, Width: framesWidth - 70, Height: 18}, gfx.TextStyle{Size: 11, Color: t.muted})
		c.LabelAligned(row.value, gfx.Rect{X: box.X + 10, Y: y, Width: framesWidth - 20, Height: 18}, gfx.TextStyle{Size: 11, Color: t.text}, gfx.AlignRight)
	}
}
