//go:build linux || darwin

package desktop

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/store"
	"vivaterm/internal/termview"
	"vivaterm/locales"
)

func openFontTest(t *testing.T, cfg store.Settings, src *fontSource, logf func(string)) (*Window, *headless.Session) {
	t.Helper()
	w, err := openWindow(cfg, []string{"/bin/sh", "-c", "cat"}, "", false, src)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if logf != nil {
		w.fontLog = logf
	}
	s, err := headless.Open(w.Config(), nil, headless.Options{Scale: 1})
	if err != nil {
		w.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.Close()
		w.Close()
	})
	return w, s
}

func frameUntil(t *testing.T, s *headless.Session, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
}

func TestFontLoadDoesNotBlockFirstFrameAndUpdatesViews(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once atomic.Bool
	src := newFontSource(func() (fontCatalog, error) {
		if once.CompareAndSwap(false, true) {
			close(started)
		}
		<-release
		return fontCatalog{
			installed: []string{"Hack", "Noto Mono"},
			mono:      []string{"Hack", "Noto Mono"},
		}, nil
	})
	cfg := store.Default()
	cfg.Font.Family = "Hack, Noto Mono"
	w, s := openFontTest(t, cfg, src, nil)
	<-started
	// The window opens and paints while enumeration is still blocked.
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	view := w.active()
	if view == nil {
		t.Fatal("no active terminal view")
	}
	if view.Face != gfx.MonoSystem {
		t.Fatalf("face during load = %d, want MonoSystem fallback", view.Face)
	}
	close(release)
	frameUntil(t, s, "font face update", func() bool {
		return w.fontsLoaded && gfx.MonoFamilyName(view.Face) == "Hack"
	})
	if got := gfx.MonoFamilyName(view.Face); got != "Hack" {
		t.Fatalf("primary face = %q, want Hack", got)
	}
	if got := gfx.MonoFallbacks(view.Face); len(got) != 1 || got[0] != "Noto Mono" {
		t.Fatalf("fallbacks = %v, want [Noto Mono]", got)
	}
	input := view.Text(app.TextInputContext{Terminal: true})
	if input == nil || input.MonoFace != view.Face {
		t.Fatalf("preedit input = %+v, want MonoFace %d", input, view.Face)
	}
}

func TestFontLoadFailureEmptyAndLogging(t *testing.T) {
	for _, tc := range []struct {
		name string
		load func() (fontCatalog, error)
	}{
		{"error", func() (fontCatalog, error) { return fontCatalog{}, errors.New("no fontconfig") }},
		{"empty", func() (fontCatalog, error) { return fontCatalog{}, nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var lines []string
			src := newFontSource(tc.load)
			w, s := openFontTest(t, store.Default(), src, func(line string) { lines = append(lines, line) })
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			frameUntil(t, s, "fallback adoption", func() bool { return w.fontsLoaded })
			view := w.active()
			if view == nil || view.Face != gfx.MonoSystem {
				t.Fatalf("fallback face = %+v, want MonoSystem", view)
			}
			w.preferences()
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			note, danger := w.fontNote()
			if note != locales.FontNoneUsable() || !danger {
				t.Fatalf("fontNote = %q danger=%v, want %q true", note, danger, locales.FontNoneUsable())
			}
			if len(lines) == 0 || !strings.Contains(lines[0], "E204") {
				t.Fatalf("logged lines = %q, want E204", lines)
			}
			if len(lines) != 1 {
				t.Fatalf("E204 logged %d times, want once: %q", len(lines), lines)
			}
		})
	}
}

func TestFontHotUpdatePreviewAndNoReenumeration(t *testing.T) {
	var calls atomic.Int32
	src := newFontSource(func() (fontCatalog, error) {
		calls.Add(1)
		return fontCatalog{
			installed: []string{"Arial", "Hack", "Mono Two"},
			mono:      []string{"Hack", "Mono Two"},
		}, nil
	})
	cfg := store.Default()
	cfg.Font.Family = "Hack"
	var lines []string
	w, s := openFontTest(t, cfg, src, func(line string) { lines = append(lines, line) })
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	frameUntil(t, s, "initial font load", func() bool { return w.fontsLoaded })
	first := w.active()
	if first == nil || gfx.MonoFamilyName(first.Face) != "Hack" {
		t.Fatalf("initial face = %d/%q", first.Face, gfx.MonoFamilyName(first.Face))
	}
	// Opening a second tab picks up the loaded catalog without another
	// enumeration.
	if err := w.openTab(w.defaultProfile); err != nil {
		t.Fatal(err)
	}
	second := w.active()
	if second == nil || second == first || gfx.MonoFamilyName(second.Face) != "Hack" {
		t.Fatalf("new tab face = %v/%q", second, gfx.MonoFamilyName(second.Face))
	}
	// Live settings edit updates every view immediately.
	w.settings.Font.Family = "Mono Two"
	w.apply(w.settings)
	for _, v := range []*termview.View{first, second} {
		if gfx.MonoFamilyName(v.Face) != "Mono Two" {
			t.Fatalf("updated face = %q, want Mono Two", gfx.MonoFamilyName(v.Face))
		}
	}
	// A proportional first candidate is skipped, reported, and logged once per
	// list even across repaints and multiple views.
	w.settings.Font.Family = "Arial, Hack"
	w.apply(w.settings)
	w.apply(w.settings)
	if len(lines) != 1 || !strings.Contains(lines[0], "E204") || !strings.Contains(lines[0], "skipped non-monospace family \"Arial\"") {
		t.Fatalf("proportional log = %q", lines)
	}
	note, danger := w.fontNote()
	if note != locales.FontWideFirst("Arial", "Hack") || !danger {
		t.Fatalf("fontNote = %q danger=%v", note, danger)
	}
	// Missing custom names use the same selection result.
	w.settings.Font.Family = "Missing, Hack"
	w.apply(w.settings)
	note, danger = w.fontNote()
	if note != locales.FontMissing("Missing", "Hack") || danger {
		t.Fatalf("missing note = %q danger=%v", note, danger)
	}
	// The catalog stays cached; edits never enumerate again.
	if calls.Load() != 1 {
		t.Fatalf("enumerator called %d times, want 1", calls.Load())
	}
	if got := w.monoFamilies(); len(got) != 2 || got[0] != "Hack" || got[1] != "Mono Two" {
		t.Fatalf("picker families = %v", got)
	}
	if face := w.faceForSettings(store.Settings{Font: store.Font{Family: "Mono Two"}}); gfx.MonoFamilyName(face) != "Mono Two" {
		t.Fatalf("preview face = %q", gfx.MonoFamilyName(face))
	}
}

func TestFontLateDeliveryAfterCloseIsRefused(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	src := newFontSource(func() (fontCatalog, error) {
		close(started)
		<-release
		return fontCatalog{installed: []string{"Hack"}, mono: []string{"Hack"}}, nil
	})
	w, err := openWindow(store.Default(), []string{"/bin/sh", "-c", "cat"}, "", false, src)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	s, err := headless.Open(w.Config(), nil, headless.Options{Scale: 1})
	if err != nil {
		w.Close()
		t.Fatal(err)
	}
	<-started
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	s.Close()
	w.Close()
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := src.snapshot(); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("font source did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// Give a refused Post worker time to return; window fields must stay
	// untouched and no panic may occur.
	time.Sleep(20 * time.Millisecond)
	if w.fontsLoaded {
		t.Fatal("closed window adopted a late font result")
	}
}

func TestFontTruncationHintAndLog(t *testing.T) {
	var installed, mono []string
	for i := 0; i < 11; i++ {
		name := "Cap" + string(rune('A'+i))
		installed = append(installed, name)
		mono = append(mono, name)
	}
	src := newFontSource(func() (fontCatalog, error) {
		return fontCatalog{installed: installed, mono: mono}, nil
	})
	cfg := store.Default()
	cfg.Font.Family = strings.Join(installed, ", ")
	var lines []string
	w, s := openFontTest(t, cfg, src, func(line string) { lines = append(lines, line) })
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	frameUntil(t, s, "font load", func() bool { return w.fontsLoaded })
	w.preferences()
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	note, danger := w.fontNote()
	if want := locales.FontTooMany("CapJ, CapK"); danger || note != want {
		t.Fatalf("truncation note = %q danger=%v, want %q", note, danger, want)
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "E204") || !strings.Contains(lines[0], "omitted 2 fallback families") {
		t.Fatalf("truncation log = %q", lines)
	}
}

func TestFontMenuOpenedBeforeCatalogUpdates(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	src := newFontSource(func() (fontCatalog, error) {
		close(started)
		<-release
		return fontCatalog{
			installed: []string{"Hack", "Noto Mono"},
			mono:      []string{"Hack", "Noto Mono"},
		}, nil
	})
	w, s := openFontTest(t, store.Default(), src, nil)
	<-started
	w.preferences()
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := s.ClickLabel(locales.Appearance()); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if !scrollTo(s, w, locales.FontAdd()) {
		t.Fatal("font add button not reachable")
	}
	if err := s.ClickLabel(locales.FontAdd()); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	popup := w.prefs.popup
	if popup == nil || popup.kind != "fontFamily" || len(popup.options) != 1 ||
		popup.options[0].value != store.EmptyFontFamily {
		t.Fatalf("popup before catalog = %+v", popup)
	}
	close(release)
	frameUntil(t, s, "font menu refresh", func() bool {
		return w.fontsLoaded && w.prefs.popup != nil && len(w.prefs.popup.options) == 3
	})
	popup = w.prefs.popup
	var values []string
	for _, o := range popup.options {
		values = append(values, o.value)
	}
	if want := []string{"Hack", "Noto Mono", store.EmptyFontFamily}; !reflect.DeepEqual(values, want) {
		t.Fatalf("popup options = %v, want %v", values, want)
	}
	if popup.selected < 0 || popup.selected >= len(popup.options) ||
		popup.options[popup.selected].value != store.EmptyFontFamily {
		t.Fatalf("selection not preserved: selected=%d options=%v", popup.selected, values)
	}
	if popup.scroll != 0 {
		t.Fatalf("scroll changed unexpectedly: %d", popup.scroll)
	}
}

func TestFontPopupRefreshPreservesScroll(t *testing.T) {
	var mono []string
	for i := 0; i < 15; i++ {
		mono = append(mono, "Mono"+string(rune('A'+i)))
	}
	w := &Window{
		settings: store.Settings{Font: store.Font{Family: "MonoA"}},
		prefs: &preferences{
			popup: &prefsPopup{
				kind: "fontFamily",
				options: []popupOption{
					{value: "MonoA"}, {value: "MonoB"}, {value: "MonoC"},
				},
				selected: 1,
				scroll:   0,
			},
		},
		fontsCatalog: fontCatalog{installed: mono, mono: mono},
		fontsLoaded:  true,
	}
	w.refreshFontPopup()
	if w.prefs.popup.selected != 1 || w.prefs.popup.options[1].value != "MonoB" {
		t.Fatalf("selection moved: %+v", w.prefs.popup)
	}
	// Scroll stays at zero when the selected option is visible.
	if w.prefs.popup.scroll != 0 {
		t.Fatalf("scroll = %d", w.prefs.popup.scroll)
	}
	// A scrolled menu keeps its scroll while the selected entry is still in view.
	w.prefs.popup.selected = 10
	w.prefs.popup.scroll = 5
	w.refreshFontPopup()
	if w.prefs.popup.scroll != 5 || w.prefs.popup.selected != 10 {
		t.Fatalf("scroll/selected after refresh = %d/%d", w.prefs.popup.scroll, w.prefs.popup.selected)
	}
}

func TestFontPostRefusedRetriesOnOwnerEnsure(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	src := newFontSource(func() (fontCatalog, error) {
		close(started)
		<-release
		return fontCatalog{installed: []string{"Hack"}, mono: []string{"Hack"}}, nil
	})
	cfg := store.Default()
	cfg.Font.Family = "Hack"
	w, err := openWindow(cfg, []string{"/bin/sh", "-c", "cat"}, "", false, src)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	<-started
	if w.fontsLoaded {
		t.Fatal("catalog loaded before release")
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := src.snapshot(); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("source did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	if w.fontsLoaded {
		t.Fatal("unbound worker touched window state")
	}
	w.ensureFonts()
	if !w.fontsLoaded || gfx.MonoFamilyName(w.active().Face) != "Hack" {
		t.Fatalf("owner retry failed: loaded=%v face=%d", w.fontsLoaded, w.active().Face)
	}
}

func TestFontEmptyFamilyLogsE204(t *testing.T) {
	src := newFontSource(func() (fontCatalog, error) { return fontCatalog{}, nil })
	cfg := store.Default()
	cfg.Font.Family = ""
	var lines []string
	w, s := openFontTest(t, cfg, src, func(line string) { lines = append(lines, line) })
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	frameUntil(t, s, "empty-family fallback", func() bool { return w.fontsLoaded })
	if len(lines) != 1 || !strings.Contains(lines[0], "E204") {
		t.Fatalf("empty-family log = %q, want one E204", lines)
	}
	if w.active().Face != gfx.MonoSystem {
		t.Fatalf("empty-family face = %d, want MonoSystem", w.active().Face)
	}
}

func TestFontSharedSourceIndependentWindowsAndClose(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	src := newFontSource(func() (fontCatalog, error) {
		calls.Add(1)
		close(started)
		<-release
		return fontCatalog{
			installed: []string{"Hack", "Mono Two", "Arial"},
			mono:      []string{"Hack", "Mono Two"},
		}, nil
	})
	cfg1 := store.Default()
	cfg1.Font.Family = "Arial, Hack"
	cfg2 := store.Default()
	cfg2.Font.Family = "Hack"
	w1, err := openWindow(cfg1, []string{"/bin/sh", "-c", "cat"}, "", false, src)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer w1.Close()
	w2, err := openWindow(cfg2, []string{"/bin/sh", "-c", "cat"}, "", false, src)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	var logs1, logs2 []string
	w1.fontLog = func(line string) { logs1 = append(logs1, line) }
	w2.fontLog = func(line string) { logs2 = append(logs2, line) }
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := src.snapshot(); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("source did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	w1.ensureFonts()
	if !w1.fontsLoaded || gfx.MonoFamilyName(w1.active().Face) != "Hack" {
		t.Fatalf("window 1 face = %d", w1.active().Face)
	}
	if len(logs1) != 1 || !strings.Contains(logs1[0], "Arial") {
		t.Fatalf("window 1 log = %q", logs1)
	}
	if w2.fontsLoaded || len(logs2) != 0 {
		t.Fatalf("window 2 adopted shared state: loaded=%v logs=%q", w2.fontsLoaded, logs2)
	}
	w2.ensureFonts()
	if !w2.fontsLoaded || gfx.MonoFamilyName(w2.active().Face) != "Hack" {
		t.Fatalf("window 2 face = %d", w2.active().Face)
	}
	if len(logs2) != 0 {
		t.Fatalf("window 2 inherited window 1 fault: %q", logs2)
	}
	w2.Close()
	// Closing one window leaves the other and the source usable.
	w1.apply(w1.settings)
	if !w1.fontsLoaded || gfx.MonoFamilyName(w1.active().Face) != "Hack" {
		t.Fatal("closing window 2 disturbed window 1")
	}
	if calls.Load() != 1 {
		t.Fatalf("shared source enumerated %d times, want 1", calls.Load())
	}
}
