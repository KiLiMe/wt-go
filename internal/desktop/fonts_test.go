package desktop

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/fault"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

func TestSelectFontChoiceMainAndFallbacks(t *testing.T) {
	cat := fontCatalog{
		installed: []string{"Wide", "GRID", "CJK", "Emoji", "Proportional"},
		mono:      []string{"GRID", "CJK", "Emoji"},
	}
	got := selectFontChoice(cat, "Wide, Missing, 'GRID', CJK, Absent, Emoji")
	if got.Primary != "GRID" {
		t.Fatalf("primary = %q, want GRID", got.Primary)
	}
	if !reflect.DeepEqual(got.Fallbacks, []string{"CJK", "Emoji"}) {
		t.Fatalf("fallbacks = %v, want [CJK Emoji]", got.Fallbacks)
	}
	if got.Proportional != "Wide" {
		t.Fatalf("proportional = %q, want Wide", got.Proportional)
	}
	if !reflect.DeepEqual(got.Missing, []string{"Missing", "Absent"}) {
		t.Fatalf("missing = %v", got.Missing)
	}
	if got.SystemFallback || !got.needsFault() {
		t.Fatalf("choice = %+v, want primary with E204 from skipped family", got)
	}
	if _, ok := fault.In(got.faultDetail("Wide, Missing, 'GRID', CJK, Absent, Emoji")); ok {
		t.Fatal("faultDetail should not contain a code without fault.Line")
	}
	if line := fault.Line(fault.BadFont, got.faultDetail("x")); !strings.Contains(line, string(fault.BadFont)) || !strings.Contains(line, "skipped non-monospace family \"Wide\"") {
		t.Fatalf("fault line = %q", line)
	}
	if face := fontFace(got); gfx.MonoFamilyName(face) != "GRID" || !reflect.DeepEqual(gfx.MonoFallbacks(face), []string{"CJK", "Emoji"}) {
		t.Fatalf("face = %d name=%q fallbacks=%v", face, gfx.MonoFamilyName(face), gfx.MonoFallbacks(face))
	}
}

func TestSelectFontChoiceGenericAndDedup(t *testing.T) {
	cat := fontCatalog{installed: []string{"Hack"}, mono: []string{"Hack"}}
	got := selectFontChoice(cat, "monospace")
	if got.Primary != "monospace" || !got.Generic || got.SystemFallback || got.needsFault() {
		t.Fatalf("explicit monospace = %+v", got)
	}
	// The generic name is recognized case-insensitively; no E204 is emitted for
	// a safe generic alias.
	if face := fontFace(got); face != gfx.MonoSystem {
		t.Fatalf("generic face = %d, want MonoSystem", face)
	}
	got = selectFontChoice(cat, "sans-serif")
	if got.Primary != "monospace" || !got.SystemFallback || got.Proportional != "sans-serif" {
		t.Fatalf("sans-serif = %+v", got)
	}
	got = selectFontChoice(cat, "Hack, hack, HACK")
	if got.Primary != "Hack" || len(got.Fallbacks) != 0 {
		t.Fatalf("dedup = %+v", got)
	}
	got = selectFontChoice(cat, "monospace, Hack")
	if got.Primary != "monospace" || !reflect.DeepEqual(got.Fallbacks, []string{"Hack"}) || !got.Generic {
		t.Fatalf("generic with fallback = %+v", got)
	}
	if face := fontFace(got); gfx.MonoFamilyName(face) != "" || !reflect.DeepEqual(gfx.MonoFallbacks(face), []string{"Hack"}) {
		t.Fatalf("generic fallback face = %d name=%q fallbacks=%v", face, gfx.MonoFamilyName(face), gfx.MonoFallbacks(face))
	}
}

func TestSelectFontChoiceNoUsableOrProportionalOnly(t *testing.T) {
	cat := fontCatalog{installed: []string{"Arial"}, mono: nil}
	got := selectFontChoice(cat, "Missing, Arial")
	if got.Primary != store.EmptyFontFamily || !got.SystemFallback || got.Proportional != "Arial" {
		t.Fatalf("proportional only = %+v", got)
	}
	if !reflect.DeepEqual(got.Missing, []string{"Missing"}) {
		t.Fatalf("missing = %v", got.Missing)
	}
	if face := fontFace(got); face != gfx.MonoSystem {
		t.Fatalf("fallback face = %d, want MonoSystem", face)
	}
	if line := fault.Line(fault.BadFont, got.faultDetail("Missing, Arial")); !strings.Contains(line, string(fault.BadFont)) ||
		!strings.Contains(line, "no usable monospace family") || !strings.Contains(line, "skipped non-monospace family \"Arial\"") {
		t.Fatalf("fault line = %q", line)
	}
	// Empty/unavailable enumeration trusts neither named fonts nor the generic
	// alias; it always uses the safe fallback and reports E204.
	got = selectFontChoice(fontCatalog{}, store.DefaultFontFamily())
	if got.Primary != store.EmptyFontFamily || !got.SystemFallback || !got.needsFault() {
		t.Fatalf("empty catalog = %+v", got)
	}
	// A system without installed mono fonts still accepts the explicit generic
	// alias when enumeration itself worked.
	cat = fontCatalog{installed: []string{"Arial"}}
	got = selectFontChoice(cat, store.DefaultFontFamily())
	if got.Primary != store.EmptyFontFamily || got.SystemFallback || got.needsFault() {
		t.Fatalf("default without mono = %+v", got)
	}
}

func TestSelectFontChoiceDefaultCandidates(t *testing.T) {
	cat := fontCatalog{
		installed: []string{"DejaVu Sans Mono", "Hack", "Liberation Mono", "Arial"},
		mono:      []string{"DejaVu Sans Mono", "Hack", "Liberation Mono"},
	}
	got := selectFontChoice(cat, store.DefaultFontFamily())
	if got.Primary != "DejaVu Sans Mono" || !reflect.DeepEqual(got.Fallbacks, []string{"Hack", "Liberation Mono", "monospace"}) {
		t.Fatalf("default = %+v", got)
	}
	if len(got.Missing) != 0 || got.Proportional != "" || got.needsFault() {
		t.Fatalf("default guesses should be silent: %+v", got)
	}
	// Custom missing names are reported, default guesses are not.
	got = selectFontChoice(cat, "Missing, "+store.DefaultFontFamily())
	if !reflect.DeepEqual(got.Missing, []string{"Missing"}) || got.Primary != "DejaVu Sans Mono" {
		t.Fatalf("custom missing = %+v", got)
	}
	// Legacy keeps the generic tail of the default list as a fallback after an
	// installed primary.
	if got.Fallbacks[len(got.Fallbacks)-1] != store.EmptyFontFamily {
		t.Fatalf("generic tail = %v", got.Fallbacks)
	}
}

func TestSelectFontChoiceFallbackCapAndNames(t *testing.T) {
	installed := make([]string, 0, 12)
	mono := make([]string, 0, 12)
	for i := 0; i < 12; i++ {
		name := "Mono" + string(rune('A'+i))
		installed = append(installed, name)
		mono = append(mono, name)
	}
	cat := fontCatalog{installed: installed, mono: mono}
	names := make([]string, 0, 15)
	for i := 0; i < 12; i++ {
		names = append(names, "Mono"+string(rune('A'+i)))
	}
	names = append(names, strings.Repeat("x", 97), "bad,name", "ctl\nname")
	got := selectFontNames(cat, names)
	if got.Primary != "MonoA" || len(got.Fallbacks) != fontFallbackLimit {
		t.Fatalf("cap = primary %q fallbacks %d", got.Primary, len(got.Fallbacks))
	}
	if !reflect.DeepEqual(got.Truncated, []string{"MonoJ", "MonoK", "MonoL"}) {
		t.Fatalf("truncated = %v", got.Truncated)
	}
	if len(got.Invalid) != 3 {
		t.Fatalf("invalid = %v", got.Invalid)
	}
	if face := fontFace(got); len(gfx.MonoFallbacks(face)) != fontFallbackLimit {
		t.Fatalf("face fallbacks = %v", gfx.MonoFallbacks(face))
	}
	// Exactly 96 bytes is accepted; one more is not.
	okName := strings.Repeat("a", 96)
	cat = fontCatalog{installed: []string{okName}, mono: []string{okName}}
	if got := selectFontNames(cat, []string{okName}); got.Primary != okName || len(got.Invalid) != 0 {
		t.Fatalf("96-byte name = %+v", got)
	}
	if got := selectFontNames(cat, []string{strings.Repeat("a", 97)}); got.Primary != store.EmptyFontFamily || len(got.Invalid) != 1 || !got.SystemFallback {
		t.Fatalf("97-byte name = %+v", got)
	}
}

func TestMonoFamiliesFiltersAndSorts(t *testing.T) {
	cat := fontCatalog{mono: []string{"zMono", "AMono", "zmono", "bad,name", strings.Repeat("x", 97), " AMono "}}
	got := cat.monoFamilies()
	if !reflect.DeepEqual(got, []string{"AMono", "zMono"}) {
		t.Fatalf("monoFamilies = %v", got)
	}
}

func TestFontSourceLoadsOnceConcurrently(t *testing.T) {
	var calls atomic.Int32
	gate := make(chan struct{})
	src := newFontSource(func() (fontCatalog, error) {
		calls.Add(1)
		<-gate
		return fontCatalog{installed: []string{"Hack"}, mono: []string{"Hack"}}, nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch := src.loadAsync()
			<-ch
		}()
	}
	close(gate)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("enumerator called %d times, want 1", calls.Load())
	}
	cat, ok := src.snapshot()
	if !ok || !reflect.DeepEqual(cat.mono, []string{"Hack"}) {
		t.Fatalf("snapshot = %+v loaded=%v", cat, ok)
	}
}

func TestFontSourceFailureAndPanicFallback(t *testing.T) {
	src := newFontSource(func() (fontCatalog, error) { return fontCatalog{}, errors.New("boom") })
	<-src.loadAsync()
	cat, ok := src.snapshot()
	if !ok || !cat.unavailable || cat.err == nil {
		t.Fatalf("failure snapshot = %+v", cat)
	}
	if got := selectFontChoice(cat, "Hack"); !got.SystemFallback || got.Primary != store.EmptyFontFamily {
		t.Fatalf("failure choice = %+v", got)
	}
	src = newFontSource(func() (fontCatalog, error) { panic("boom") })
	<-src.loadAsync()
	cat, ok = src.snapshot()
	if !ok || !cat.unavailable || cat.err == nil {
		t.Fatalf("panic snapshot = %+v", cat)
	}
	src = newFontSource(func() (fontCatalog, error) { return fontCatalog{}, nil })
	<-src.loadAsync()
	cat, ok = src.snapshot()
	if !ok || !cat.unavailable {
		t.Fatalf("empty snapshot = %+v", cat)
	}
}

func TestSelectFontFallbackKeepsProportionalAndGenericLikeLegacy(t *testing.T) {
	cat := fontCatalog{
		installed: []string{"Hack", "GRID", "CJK", "Arial", "Wide"},
		mono:      []string{"Hack", "GRID", "CJK"},
	}
	for _, tc := range []struct {
		family       string
		primary      string
		fallbacks    []string
		proportional string
		missing      []string
		invalid      int
		fault        bool
	}{
		{"Hack, Arial", "Hack", []string{"Arial"}, "", nil, 0, false},
		{"Hack, serif", "Hack", []string{"serif"}, "", nil, 0, false},
		{"GRID, Arial, CJK", "GRID", []string{"Arial", "CJK"}, "", nil, 0, false},
		{"Wide, Hack, Arial", "Hack", []string{"Arial"}, "Wide", nil, 0, true},
		{"Arial, Hack", "Hack", nil, "Arial", nil, 0, true},
		{"Hack, Wide", "Hack", []string{"Wide"}, "", nil, 0, false},
		{"Hack, Missing, serif", "Hack", []string{"serif"}, "", []string{"Missing"}, 0, false},
		{"Hack, " + strings.Repeat("x", 97), "Hack", nil, "", nil, 1, true},
		{"Arial, Missing", "monospace", nil, "Arial", []string{"Missing"}, 0, true},
	} {
		got := selectFontChoice(cat, tc.family)
		if got.Primary != tc.primary || !reflect.DeepEqual(got.Fallbacks, tc.fallbacks) ||
			got.Proportional != tc.proportional || !reflect.DeepEqual(got.Missing, tc.missing) ||
			len(got.Invalid) != tc.invalid || got.needsFault() != tc.fault {
			t.Errorf("selectFontChoice(%q) = %+v, want primary=%q fallbacks=%v prop=%q missing=%v invalid=%d fault=%v",
				tc.family, got, tc.primary, tc.fallbacks, tc.proportional, tc.missing, tc.invalid, tc.fault)
		}
	}
}

func TestFontNoteCombinesMissingInvalidAndTruncated(t *testing.T) {
	installed := []string{"Hack", "Arial", "MonoB", "MonoC", "MonoD", "MonoE", "MonoF", "MonoG", "MonoH", "MonoI", "MonoJ"}
	mono := []string{"Hack", "MonoB", "MonoC", "MonoD", "MonoE", "MonoF", "MonoG", "MonoH", "MonoI", "MonoJ"}
	cat := fontCatalog{installed: installed, mono: mono}
	w := &Window{settings: store.Default(), fontsCatalog: cat, fontsLoaded: true}
	w.settings.Font.Family = "Hack, " + strings.Join(installed[1:], ", ") + ", Missing"
	note, danger := w.fontNote()
	if danger || !strings.Contains(note, locales.FontMissing("Missing", "Hack")) ||
		!strings.Contains(note, locales.FontTooMany("MonoI, MonoJ")) {
		t.Fatalf("missing+truncation note = %q danger=%v", note, danger)
	}
	w.settings.Font.Family = "Hack, Arial, " + strings.Repeat("x", 97)
	note, danger = w.fontNote()
	if danger || !strings.Contains(note, locales.FontInvalid(strings.Repeat("x", 97), "Hack")) {
		t.Fatalf("invalid note = %q danger=%v", note, danger)
	}
	w.settings.Font.Family = "Hack, Arial"
	if note, danger := w.fontNote(); note != "" || danger {
		t.Fatalf("fallback-only note = %q danger=%v", note, danger)
	}
	w.settings.Font.Family = "Arial"
	note, danger = w.fontNote()
	if !danger || note != locales.FontWideFirst("Arial", "monospace") {
		t.Fatalf("proportional-only note = %q danger=%v", note, danger)
	}
}

func TestFontWarnedEmptyFamilyUsesSentinel(t *testing.T) {
	w := &Window{}
	var lines []string
	w.fontLog = func(line string) { lines = append(lines, line) }
	bad := fontChoice{Primary: store.EmptyFontFamily, Generic: true, SystemFallback: true}
	w.noteFontFault("", bad)
	w.noteFontFault("", bad)
	if len(lines) != 1 || !strings.Contains(lines[0], "E204") {
		t.Fatalf("empty-family log = %q, want one E204", lines)
	}
	w.noteFontFault("", fontChoice{Primary: "Hack"})
	w.noteFontFault("", bad)
	if len(lines) != 2 {
		t.Fatalf("empty-family log after reset = %q, want second E204", lines)
	}
}

func swapProcessFontSource(t *testing.T, src *fontSource) {
	t.Helper()
	old := processFontSource
	processFontSource = src
	t.Cleanup(func() { processFontSource = old })
}
