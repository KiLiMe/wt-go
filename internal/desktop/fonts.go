package desktop

import (
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/fault"
	"vivaterm/internal/store"
)

// fontNameLimit and fontFallbackLimit mirror the bounds gfx.MonoFamily and
// gfx.MonoStack enforce; the selector filters before calling them so a long or
// comma-bearing list never silently loses names inside the graphics registry.
const (
	fontNameLimit     = 96
	fontFallbackLimit = 8
)

// fontCatalog is the immutable result of enumerating the system's fonts. mono
// holds the families the platform measured as fixed-pitch; installed holds every
// installed family, so a name can be told apart from one that is merely
// proportional. unavailable records an enumeration failure or an empty system
// list, which always falls back instead of trusting the generic alias.
type fontCatalog struct {
	installed   []string
	mono        []string
	err         error
	unavailable bool
}

// fontChoice is the pure result of checking a font.family list against a
// catalog. Primary is the installed monospace family (or the generic monospace
// fallback); Fallbacks are the remaining installed monospace candidates in
// list order, capped at fontFallbackLimit.
type fontChoice struct {
	Primary        string
	Fallbacks      []string
	Missing        []string
	Proportional   string
	Invalid        []string
	Truncated      []string
	SystemFallback bool
	Generic        bool
}

// selectFontChoice applies the legacy selection rules to a settings family list.
func selectFontChoice(cat fontCatalog, family string) fontChoice {
	if strings.TrimSpace(family) == "" {
		family = store.DefaultFontFamily()
	}
	return selectFontNames(cat, store.FontNames(family))
}

// selectFontNames is selectFontChoice over already parsed candidate names. It
// is pure: it does not inspect the system or call gfx. The returned names are
// valid for gfx.MonoFamily/MonoStack (at most 96 bytes, no comma or control
// characters) and Fallbacks stays within gfx.MaxMonoFallbacks.
func selectFontNames(cat fontCatalog, names []string) fontChoice {
	installed := make(map[string]bool, len(cat.installed))
	for _, name := range cat.installed {
		installed[strings.ToLower(strings.TrimSpace(name))] = true
	}
	mono := make(map[string]bool, len(cat.mono))
	for _, name := range cat.mono {
		mono[strings.ToLower(strings.TrimSpace(name))] = true
	}
	defaults := store.FontNames(store.DefaultFontFamily())
	unavailable := cat.unavailable || cat.err != nil || (len(cat.installed) == 0 && len(cat.mono) == 0)

	var choice fontChoice
	selected := map[string]bool{}
	addUnique := func(list []string, value string) []string {
		for _, v := range list {
			if strings.EqualFold(v, value) {
				return list
			}
		}
		return append(list, value)
	}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		// Legacy checks monospace only while looking for the primary; once it
		// exists, later installed families and generic aliases keep their order
		// as glyph fallbacks (Viva skips unknown fallbacks itself). Invalid
		// names are always dropped: gfx would silently reject them.
		if !validFontName(name) {
			choice.Invalid = addUnique(choice.Invalid, name)
			continue
		}
		lower := strings.ToLower(name)
		generic := isGenericFont(lower)
		genericMono := lower == "monospace" || lower == "ui-monospace"
		if choice.Primary == "" {
			if generic {
				if genericMono && !unavailable {
					choice.Primary = name
					choice.Generic = true
					selected[lower] = true
					continue
				}
				if !genericMono && choice.Proportional == "" {
					choice.Proportional = name
				}
				continue
			}
			if !installed[lower] {
				// Default names are guesses about this machine; missing ones are
				// not news, as in the legacy diagnostic.
				if !containsFold(defaults, name) {
					choice.Missing = append(choice.Missing, name)
				}
				continue
			}
			if !mono[lower] {
				if choice.Proportional == "" {
					choice.Proportional = name
				}
				continue
			}
			choice.Primary = name
			selected[lower] = true
			continue
		}
		// Primary already chosen: missing names are still skipped, while
		// installed families (proportional or not) and generic names keep their
		// order as fallbacks, deduplicated and capped.
		if !generic && !installed[lower] {
			if !containsFold(defaults, name) {
				choice.Missing = append(choice.Missing, name)
			}
			continue
		}
		if selected[lower] {
			continue
		}
		if len(choice.Fallbacks) < fontFallbackLimit {
			choice.Fallbacks = append(choice.Fallbacks, name)
			selected[lower] = true
			continue
		}
		choice.Truncated = addUnique(choice.Truncated, name)
	}
	if choice.Primary == "" {
		choice.Primary = store.EmptyFontFamily
		choice.Generic = true
		choice.SystemFallback = true
		choice.Fallbacks = nil
	}
	return choice
}

// validFontName mirrors gfx's family bounds: at most 96 bytes, no comma, and
// no control characters.
func validFontName(name string) bool {
	if name == "" || len(name) > fontNameLimit || strings.Contains(name, ",") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func containsFold(list []string, want string) bool {
	for _, v := range list {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}

func isGenericFont(name string) bool {
	switch name {
	case "monospace", "ui-monospace", "serif", "ui-serif", "sans-serif", "system-ui", "ui-sans-serif", "-apple-system", "blinkmacsystemfont":
		return true
	}
	return false
}

// fontFace turns a validated choice into the Viva face the grid and the IME
// preedit draw with. A generic or missing primary maps to MonoSystem, the safe
// built-in monospace face; fallbacks are installed monospace families.
func fontFace(choice fontChoice) gfx.MonoFace {
	base := gfx.MonoSystem
	if !choice.Generic && !choice.SystemFallback && choice.Primary != "" {
		base = gfx.MonoFamily(choice.Primary)
	}
	if len(choice.Fallbacks) == 0 {
		return base
	}
	return gfx.MonoStack(base, choice.Fallbacks...)
}

// needsFault reports whether the selection should produce an E204 diagnostic.
func (c fontChoice) needsFault() bool {
	return c.SystemFallback || c.Proportional != "" || len(c.Invalid) > 0 || len(c.Truncated) > 0
}

// faultDetail is the run-specific part of the E204 line: reasons are listed in
// the order the selection encountered them, followed by the chosen primary.
func (c fontChoice) faultDetail(list string) string {
	var parts []string
	if c.SystemFallback {
		parts = append(parts, fmt.Sprintf("no usable monospace family in %q", list))
	}
	if c.Proportional != "" {
		parts = append(parts, fmt.Sprintf("skipped non-monospace family %q in %q", c.Proportional, list))
	}
	if len(c.Invalid) > 0 {
		parts = append(parts, fmt.Sprintf("ignored invalid family name(s) %s in %q", strings.Join(c.Invalid, ", "), list))
	}
	if len(c.Truncated) > 0 {
		parts = append(parts, fmt.Sprintf("omitted %d fallback families beyond %d in %q: %s", len(c.Truncated), fontFallbackLimit, list, strings.Join(c.Truncated, ", ")))
	}
	return strings.Join(parts, "; ") + fmt.Sprintf(", using %q as the primary font", c.Primary)
}

// fontSource loads the system font lists once, off the window thread, and
// shares the immutable result with every window that uses the source. The
// process-level source lives for the process lifetime, matching the legacy
// census cache; tests inject their own source.
type fontSource struct {
	mu     sync.Mutex
	load   func() (fontCatalog, error)
	start  bool
	done   chan struct{}
	result fontCatalog
	loaded bool
}

func newFontSource(load func() (fontCatalog, error)) *fontSource {
	return &fontSource{load: load}
}

var processFontSource = newFontSource(func() (fontCatalog, error) {
	return fontCatalog{
		installed: app.FontFamilies(),
		mono:      app.MonospaceFamilies(),
	}, nil
})

// snapshot returns the loaded catalog without blocking or starting work.
func (s *fontSource) snapshot() (fontCatalog, bool) {
	if s == nil {
		return fontCatalog{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.result, s.loaded
}

// loadAsync starts the one background enumeration and returns a channel closed
// when the catalog is ready. It never blocks the caller.
func (s *fontSource) loadAsync() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done == nil {
		s.done = make(chan struct{})
		go s.run()
	}
	return s.done
}

func (s *fontSource) run() {
	var cat fontCatalog
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("font enumeration panicked: %v", r)
			}
		}()
		if s.load != nil {
			cat, err = s.load()
		}
	}()
	if err != nil {
		cat = fontCatalog{err: err}
	}
	if len(cat.installed) == 0 && len(cat.mono) == 0 {
		cat.unavailable = cat.unavailable || err != nil
	}
	s.mu.Lock()
	cat.err = err
	if cat.err != nil || (len(cat.installed) == 0 && len(cat.mono) == 0) {
		cat.unavailable = true
	}
	s.result = cat
	s.loaded = true
	close(s.done)
	s.mu.Unlock()
}

// monoFamilies lists valid, deduplicated monospace families for the settings
// picker, in the platform's sorted order.
func (c fontCatalog) monoFamilies() []string {
	var out []string
	seen := map[string]bool{}
	for _, raw := range c.mono {
		name := strings.TrimSpace(raw)
		if !validFontName(name) {
			continue
		}
		lower := strings.ToLower(name)
		if seen[lower] {
			continue
		}
		seen[lower] = true
		out = append(out, name)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

// fontSourceOrDefault returns the process-level source unless a test supplied
// its own.
func (w *Window) fontSourceOrDefault() *fontSource {
	if w.fontSource != nil {
		return w.fontSource
	}
	return processFontSource
}

// requestFonts starts the one background enumeration if the catalog is not yet
// in the window. It is called only on the window thread and does not wait.
func (w *Window) requestFonts() {
	if w.fontsLoaded || w.fontsWaiting {
		return
	}
	src := w.fontSourceOrDefault()
	if _, ok := src.snapshot(); ok {
		return
	}
	w.fontsWaiting = true
	done := src.loadAsync()
	go func() {
		<-done
		cat, ok := src.snapshot()
		if !ok {
			return
		}
		// The worker never touches window fields: Delivery.Post runs the
		// adoption on the loop thread, and a refused post is retried by the
		// next owner-thread paint/sync from the shared snapshot.
		if !w.delivery.Post(func() {
			w.fontsWaiting = false
			w.adoptFontCatalog(cat)
		}) {
			// Queue full or the loop is not bound yet: wake the owner thread so
			// ensureFonts adopts the cached snapshot without touching window
			// fields from this worker.
			w.inv.Invalidate()
		}
	}()
}

// adoptFontCatalog installs the loaded catalog on the window thread and applies
// the current settings to every view and the settings preview.
func (w *Window) adoptFontCatalog(cat fontCatalog) {
	w.fontsCatalog = cat
	w.fontsLoaded = true
	w.fontsWaiting = false
	w.refreshFontPopup()
	w.apply(w.settings)
	// apply updates existing views; log even when the window currently has no
	// terminal view visible.
	choice := selectFontChoice(cat, w.settings.Font.Family)
	w.noteFontFault(w.settings.Font.Family, choice)
}

// ensureFonts adopts a catalog that finished before the window loop bound, or
// starts the background load. Called at the start of paint without blocking.
func (w *Window) ensureFonts() {
	if w.fontsLoaded {
		return
	}
	src := w.fontSourceOrDefault()
	if cat, ok := src.snapshot(); ok {
		w.adoptFontCatalog(cat)
		return
	}
	w.requestFonts()
}

// currentFontCatalog returns the applied catalog, or the cached snapshot when
// the worker has finished but delivery has not run yet. It never blocks.
func (w *Window) currentFontCatalog() (fontCatalog, bool) {
	if w.fontsLoaded {
		return w.fontsCatalog, true
	}
	cat, ok := w.fontSourceOrDefault().snapshot()
	if !ok {
		return fontCatalog{}, false
	}
	return cat, true
}

// faceForSettings resolves the face for a settings draft, using MonoSystem
// while the font catalog is still loading.
func (w *Window) faceForSettings(s store.Settings) gfx.MonoFace {
	cat, ok := w.currentFontCatalog()
	if !ok {
		return gfx.MonoSystem
	}
	return fontFace(selectFontChoice(cat, s.Font.Family))
}

// monoFamilies returns the loaded monospace families for the settings picker.
func (w *Window) monoFamilies() []string {
	cat, ok := w.currentFontCatalog()
	if !ok {
		return nil
	}
	return cat.monoFamilies()
}

// noteFontFault writes E204 once per configured family list, as the legacy
// terminalFont did. A list whose selection needs no diagnostic clears the
// marker so a later regression logs again.
func (w *Window) noteFontFault(family string, choice fontChoice) {
	if !choice.needsFault() {
		w.fontWarned, w.fontWarnedSet = "", false
		return
	}
	if w.fontWarnedSet && w.fontWarned == family {
		return
	}
	w.fontWarned, w.fontWarnedSet = family, true
	line := fault.Line(fault.BadFont, choice.faultDetail(family))
	if w.fontLog != nil {
		w.fontLog(line)
		return
	}
	log.Print("vivaterm: " + line)
}
