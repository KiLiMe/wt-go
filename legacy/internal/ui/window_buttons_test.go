package ui

import (
	myui "github.com/egoist/mygo/ui"
	"slices"
	"testing"
	"vivaterm/locales"
)

// stripWidth is the width the tests draw the strip in: wide enough for a tab
// and the three window buttons.
const stripWidth = 900

// TestWindowButtons covers the buttons the strip draws for a window that hides
// the desktop's: the layout's buttons at the sides it names, the button that
// restores a maximized window, and a click that asks the window for each.
func TestWindowButtons(t *testing.T) {
	draw := func(b *WindowButtons) (*myui.Tester, *windowActions) {
		act := &windowActions{}
		maximized := b != nil && b.Maximized
		st := &State{Tabs: []Tab{{Name: "PowerShell 7"}}, WindowButtons: b, Maximized: maximized}
		tt := myui.NewTester(func(c *myui.Context) { strip(c, *st, act) }, stripWidth, TabHeight*2)
		tt.Frame()
		return tt, act
	}
	// Close at the start, as a desktop that puts its buttons there names it,
	// and the other two at the end.
	tt, act := draw(&WindowButtons{Start: []string{"close"}, End: []string{"minimize", "maximize"}})
	// The buttons are named rather than written, so that a test finds them
	// where a screen reader would.
	closeAt, ok := tt.Find(locales.CloseWindow())
	if !ok {
		t.Fatalf("the strip draws no close button: %q", tt.Texts())
	}
	minAt, ok := tt.Find(locales.Minimize())
	if !ok {
		t.Fatalf("the strip draws no minimize button: %q", tt.Texts())
	}
	maxAt, ok := tt.Find(locales.Maximize())
	if !ok {
		t.Fatalf("the strip draws no maximize button: %q", tt.Texts())
	}
	tabs, _ := tt.Find("PowerShell 7")
	if !(closeAt.X < tabs.X && tabs.X < minAt.X && minAt.X < maxAt.X) {
		t.Errorf("the buttons sit at %v, %v and %v around the tabs at %v", closeAt.X, minAt.X, maxAt.X, tabs.X)
	}
	for _, label := range []string{locales.CloseWindow(), locales.Minimize(), locales.Maximize()} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"close", "minimize", "maximize"}; !slices.Equal(act.asked, want) {
		t.Errorf("the buttons asked for %q, want %q", act.asked, want)
	}

	// A maximized window draws the button that restores it.
	tt, _ = draw(&WindowButtons{End: []string{"maximize"}, Maximized: true})
	if !tt.HasText(locales.Restore()) || tt.HasText(locales.Maximize()) {
		t.Errorf("a maximized window draws %q, want the button that restores it", tt.Texts())
	}

	// The corner of a maximized window is the corner of the screen, and that is
	// where a person presses to close it: the button fills the bar to the corner,
	// so that the last pixel of the top row is the button rather than the strip
	// beside it. A restored window keeps the same button a little in from the
	// edges, where the desktop draws a frame of its own.
	tt, act = draw(&WindowButtons{End: []string{"minimize", "maximize", "close"}, Maximized: true})
	closeAt, ok = tt.Find(locales.CloseWindow())
	if !ok {
		t.Fatalf("the strip draws no close button: %q", tt.Texts())
	}
	if closeAt.X+closeAt.W != stripWidth || closeAt.Y != 0 || closeAt.H != TabHeight {
		t.Errorf("the close button of a maximized window sits at %+v, want it filling the corner of a %v-wide bar", closeAt, stripWidth)
	}
	tt.ClickAt(stripWidth-1, 0)
	if want := []string{"close"}; !slices.Equal(act.asked, want) {
		t.Errorf("a press at the corner asked for %q, want %q", act.asked, want)
	}

	// A window that keeps the desktop's buttons draws none of its own.
	tt, _ = draw(nil)
	for _, label := range []string{locales.CloseWindow(), locales.Minimize(), locales.Maximize()} {
		if tt.HasText(label) {
			t.Errorf("the strip draws %q for a window that keeps the desktop's buttons", label)
		}
	}
}

// windowActions is the window as the strip's buttons see it: it records what
// each button asked for.
type windowActions struct {
	Actions
	asked []string
}

func (a *windowActions) MinimizeWindow() { a.asked = append(a.asked, "minimize") }

func (a *windowActions) ToggleMaximizeWindow() { a.asked = append(a.asked, "maximize") }

func (a *windowActions) CloseWindow() { a.asked = append(a.asked, "close") }

func (a *windowActions) OpenSettings() { a.asked = append(a.asked, "settings") }
