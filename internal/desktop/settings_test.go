//go:build linux || darwin

package desktop

import (
	"math"
	"os"
	"strings"
	"testing"

	"vivaterm/internal/action"
	"vivaterm/internal/palette"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/locales"
)

func sysReadSettingsForTest() ([]byte, bool, error) { return sys.ReadSettings() }
func writeSettingsForTest(data []byte) error        { return sys.WriteSettings(data) }

func TestSettingsPagesAndSearch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.TabWidth = "compact"
	w, s := openTest(t, cfg)
	if err := s.ClickLabel(locales.Settings()); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prefs == nil || w.prefs.page != pageGeneral {
		t.Fatalf("page = %v prefs=%v", w.prefs, w.prefs != nil)
	}
	for _, pg := range []struct {
		id, label string
	}{
		{pageInteraction, locales.Interaction()},
		{pageAppearance, locales.Appearance()},
		{pageProfiles, locales.Profiles()},
		{pageActions, locales.Actions()},
		{pageAdvanced, locales.Advanced()},
		{pageGeneral, locales.General()},
	} {
		if err := s.ClickLabel(pg.label); err != nil {
			t.Fatalf("nav %q: %v", pg.label, err)
		}
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		if w.prefs.page != pg.id {
			t.Fatalf("page = %q, want %q", w.prefs.page, pg.id)
		}
	}
	// The search box finds settings across pages and a hit reveals the row.
	if err := s.ClickLabel(locales.SearchSettings()); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("theme"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prefs.search != "theme" {
		t.Fatalf("search = %q", w.prefs.search)
	}
	if len(searchSettingsIndex("theme")) == 0 {
		t.Fatal("index has no theme")
	}
	if err := s.ClickLabel(locales.Theme()); err != nil {
		t.Fatalf("search hit: %v", err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prefs.page != pageAppearance || w.prefs.revealKey != "theme" || w.prefs.search != "" {
		t.Fatalf("reveal: page=%q key=%q search=%q", w.prefs.page, w.prefs.revealKey, w.prefs.search)
	}
}

func TestSettingsAppearance(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	swapProcessFontSource(t, newFontSource(func() (fontCatalog, error) {
		return fontCatalog{
			installed: []string{"Hack", "Noto Mono"},
			mono:      []string{"Hack", "Noto Mono"},
		}, nil
	}))
	cfg := store.Default()
	w, s := openTest(t, cfg)
	if !pumpUntil(t, s, func() bool { return w.fontsLoaded }) {
		t.Fatal("font catalog did not load asynchronously")
	}
	view := w.active()
	if err := s.ClickLabel(locales.Settings()); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if err := s.ClickLabel(locales.Appearance()); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if !s.HasText(locales.LineOne()) {
		t.Fatal("preview is missing")
	}
	// Theme and color scheme are separate controls.
	clickOption(t, s, w, locales.Theme(), locales.Light())
	if w.settings.Theme != "light" || w.ui.dark || w.settings.ColorScheme != "Campbell" {
		t.Fatalf("theme separation: theme=%q dark=%v scheme=%q", w.settings.Theme, w.ui.dark, w.settings.ColorScheme)
	}
	clickSetting(t, s, w, locales.SchemeSearch())
	if err := s.Driver().SelectText(0, 10000); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("Solarized Dark"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	clickSetting(t, s, w, "Solarized Dark")
	solar, _ := palette.Builtin("Solarized Dark")
	if w.settings.ColorScheme != "Solarized Dark" || w.colors.Background != solar.Background {
		t.Fatalf("scheme = %q bg=%06x", w.settings.ColorScheme, w.colors.Background)
	}
	if w.settings.Theme != "light" || w.ui.dark {
		t.Fatalf("scheme changed the window theme: theme=%q dark=%v", w.settings.Theme, w.ui.dark)
	}
	// Copy as a custom scheme and remove it.
	clickSetting(t, s, w, locales.SchemeCopy())
	if len(w.settings.Schemes) != 1 || w.settings.Schemes[0].Name != "Solarized Dark (custom)" || w.settings.ColorScheme != w.settings.Schemes[0].Name {
		t.Fatalf("copy scheme: %+v current=%q", w.settings.Schemes, w.settings.ColorScheme)
	}
	if w.prefs.note != locales.SchemeCopied() {
		t.Fatalf("note = %q", w.prefs.note)
	}
	clickSetting(t, s, w, locales.SchemeCopy())
	if len(w.settings.Schemes) != 2 || w.settings.Schemes[1].Name != "Solarized Dark (custom 2)" {
		t.Fatalf("second copy: %+v", w.settings.Schemes)
	}
	clickSetting(t, s, w, locales.SchemeSearch())
	if err := s.Driver().SelectText(0, 10000); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("custom 2"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	clickSetting(t, s, w, locales.SchemeRemove())
	if len(w.settings.Schemes) != 1 || w.settings.ColorScheme != "Solarized Dark" {
		t.Fatalf("remove scheme: %+v current=%q", w.settings.Schemes, w.settings.ColorScheme)
	}
	if w.prefs.note != locales.SchemeRemoved() {
		t.Fatalf("note = %q", w.prefs.note)
	}
	// Font family picker, weight, size and line height apply live.
	scrollTo(s, w, locales.FontAdd())
	if err := s.ClickLabel(locales.FontAdd()); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	families := w.monoFamilies()
	if len(families) == 0 {
		t.Fatal("loaded catalog offered no monospace family")
	}
	pick := families[0]
	if err := s.ClickLabel(pick); err != nil {
		t.Fatalf("font pick %q: %v", pick, err)
	}
	s.Frame()
	wantFamily := pick
	if pick == locales.FontGeneric() {
		wantFamily = store.EmptyFontFamily
	}
	if !strings.HasPrefix(w.settings.Font.Family, wantFamily) {
		t.Fatalf("font family = %q, want it to start with %q", w.settings.Font.Family, wantFamily)
	}
	clickOption(t, s, w, locales.FontWeight(), formatNumber(700)+" · "+locales.WeightBold())
	if w.settings.Font.Weight != 700 {
		t.Fatalf("weight = %d", w.settings.Font.Weight)
	}
	clickSetting(t, s, w, locales.FontSize()+" +")
	if w.settings.Font.Size != cfg.Font.Size+1 {
		t.Fatalf("font size = %v", w.settings.Font.Size)
	}
	if view.FontSize != w.settings.Font.Size || view.Weight != 700 {
		t.Fatalf("view font = %v/%v", view.FontSize, view.Weight)
	}
	clickSetting(t, s, w, locales.LineHeight()+" +")
	if math.Abs(float64(w.settings.Font.LineHeight-1.3)) > .001 || math.Abs(float64(view.LineHeight-1.3)) > .001 {
		t.Fatalf("line height = %v view=%v", w.settings.Font.LineHeight, view.LineHeight)
	}
	// Padding and padding color take effect on new tabs.
	clickSetting(t, s, w, locales.Padding()+" X +")
	clickSetting(t, s, w, locales.Padding()+" Y +")
	if w.settings.Padding.X != cfg.Padding.X+1 || w.settings.Padding.Y != cfg.Padding.Y+1 {
		t.Fatalf("padding = %+v", w.settings.Padding)
	}
	if view.PaddingX != cfg.Padding.X {
		t.Fatalf("existing view padding moved: %v", view.PaddingX)
	}
	w.dispatch(action.TabNew, false)
	s.Frame()
	if next := w.active(); next == view || next.PaddingX != cfg.Padding.X+1 || next.PaddingY != cfg.Padding.Y+1 {
		t.Fatalf("new view padding = %v/%v", next.PaddingX, next.PaddingY)
	}
	// Switch back to the settings tab to keep editing its draft.
	w.tabs.Active = w.tabs.Index(w.settingsTab)
	s.Frame()
	// Opacity shows on the window palette and the view.
	clickSetting(t, s, w, locales.BackgroundOpacity()+" -")
	if math.Abs(w.settings.BackgroundOpacity-.95) > .001 {
		t.Fatalf("opacity = %v", w.settings.BackgroundOpacity)
	}
	if w.ui.background.Alpha >= .99 || view.Opacity >= .99 {
		t.Fatalf("opacity not applied: ui=%v view=%v", w.ui.background.Alpha, view.Opacity)
	}
	if !w.Config().WindowTransparency() {
		t.Fatal("transparent window not requested")
	}
	// Window switches live on the General page.
	clickSetting(t, s, w, locales.General())
	clickSetting(t, s, w, locales.AlwaysOnTop())
	if !w.settings.AlwaysOnTop {
		t.Fatal("always on top")
	}
	clickSetting(t, s, w, locales.TitleFollowsPane())
	if !w.settings.TitleFromActiveTerminal {
		t.Fatal("title follows pane")
	}
	clickSetting(t, s, w, locales.PanesPerTab()+" +")
	if w.settings.MaxPanes != cfg.MaxPanes+1 {
		t.Fatalf("max panes = %d", w.settings.MaxPanes)
	}
}

func TestSettingsGeneralInteraction(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.MaxPanes = 3
	w, s := openTest(t, cfg)
	if err := s.ClickLabel(locales.Settings()); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	startDir := t.TempDir()
	setText(t, s, w, locales.StartDirectory(), startDir)
	if w.settings.StartDirectory != startDir {
		t.Fatalf("start directory = %q", w.settings.StartDirectory)
	}
	clickOption(t, s, w, locales.NewTabPosition(), locales.BeforeFirstTab())
	if w.settings.NewTabPosition != "first" {
		t.Fatalf("new tab position = %q", w.settings.NewTabPosition)
	}
	clickOption(t, s, w, locales.TabWidth(), locales.AsWideAsName())
	if w.settings.TabWidth != "compact" {
		t.Fatalf("tab width = %q", w.settings.TabWidth)
	}
	clickSetting(t, s, w, locales.CloseOnLastTab())
	clickSetting(t, s, w, locales.ConfirmCloseWindow())
	if w.settings.CloseOnLastTab || w.settings.ConfirmCloseWindow {
		t.Fatal("close switches")
	}
	clickOption(t, s, w, locales.ConfirmClose(), locales.Never())
	if w.settings.ConfirmClose != store.ConfirmNever {
		t.Fatalf("confirm close = %q", w.settings.ConfirmClose)
	}
	// New tabs go first.
	w.dispatch(action.TabNew, false)
	s.Frame()
	if len(w.tabs.Tabs) != 3 || w.tabs.Active != 0 || w.isSettingsTab(w.tabs.Tabs[0]) {
		t.Fatalf("tabs=%d active=%d", len(w.tabs.Tabs), w.tabs.Active)
	}
	newView := w.active()
	// Switch back to the settings tab to keep editing its draft.
	w.tabs.Active = w.tabs.Index(w.settingsTab)
	s.Frame()
	// Interaction page.
	clickSetting(t, s, w, locales.Interaction())
	clickSetting(t, s, w, locales.CopyOnSelect())
	if !w.settings.CopyOnSelect || !newView.CopyOnSelect {
		t.Fatal("copy on select")
	}
	clickOption(t, s, w, locales.RightClick(), locales.Paste())
	if w.settings.RightClick != "paste" {
		t.Fatalf("right click = %q", w.settings.RightClick)
	}
	clickSetting(t, s, w, locales.RightClickCopyPastePriority())
	if w.settings.RightClickCopyPastePriority {
		t.Fatal("priority switch")
	}
	clickSetting(t, s, w, locales.Links())
	if !w.settings.Links.Open || !newView.Links.Open {
		t.Fatal("links open")
	}
	for _, row := range []struct {
		label string
		get   func() bool
	}{
		{locales.LinksProgram(), func() bool { return w.settings.Links.Program }},
		{locales.LinksURL(), func() bool { return w.settings.Links.URL }},
		{locales.LinksPath(), func() bool { return w.settings.Links.Path }},
		{locales.LinksHover(), func() bool { return w.settings.Links.Hover }},
	} {
		before := row.get()
		clickSetting(t, s, w, row.label)
		if row.get() == before {
			t.Fatalf("%q did not toggle", row.label)
		}
	}
	if !newView.Links.URL || newView.Links.Program {
		t.Fatalf("view links = %+v", newView.Links)
	}
	clickSetting(t, s, w, locales.ScrollMultiplier()+" +")
	if math.Abs(float64(w.settings.ScrollMultiplier-1.5)) > .001 {
		t.Fatalf("scroll multiplier = %v", w.settings.ScrollMultiplier)
	}
	clickOption(t, s, w, locales.ClipboardRead(), locales.Allow())
	clickOption(t, s, w, locales.ClipboardWrite(), locales.Deny())
	if w.settings.ClipboardRead != "allow" || w.settings.ClipboardWrite != "deny" {
		t.Fatalf("clipboard = %q/%q", w.settings.ClipboardRead, w.settings.ClipboardWrite)
	}
	clickSetting(t, s, w, locales.PasteMultiline())
	if w.settings.PasteMultilineConfirm {
		t.Fatal("paste multiline switch")
	}
	clickSetting(t, s, w, locales.Scrollback()+" +")
	if w.settings.ScrollbackMB != cfg.ScrollbackMB+1 {
		t.Fatalf("scrollback = %d", w.settings.ScrollbackMB)
	}
}

func TestSettingsLanguageLive(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	w, s := openTest(t, cfg)
	s.ClickLabel(locales.Settings())
	s.Frame()
	clickOption(t, s, w, locales.Language(), "简体中文")
	if w.settings.Language != "zh-Hans" || locales.Locale() != "zh-Hans" {
		t.Fatalf("language = %q locale=%q", w.settings.Language, locales.Locale())
	}
	if !s.HasText(locales.General()) {
		t.Fatal("page labels not retranslated")
	}
	clickOption(t, s, w, locales.Language(), "English")
	if w.settings.Language != "en" || locales.Locale() != "en" {
		t.Fatalf("language = %q locale=%q", w.settings.Language, locales.Locale())
	}
}

func TestSettingsSaveValidationAndReload(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	cfg := store.Default()
	w, s := openTest(t, cfg)
	if err := w.ensureSettingsFile(); err != nil {
		t.Fatal(err)
	}
	w.settingsData = nil
	s.ClickLabel(locales.Settings())
	s.Frame()
	clickOption(t, s, w, locales.TabWidth(), locales.AllTheSame())
	if w.settings.TabWidth != "equal" {
		t.Fatal("draft tab width")
	}
	clickSetting(t, s, w, locales.Save())
	if w.prefs == nil || w.prefs.note != locales.Saved() {
		t.Fatalf("save note = %v", w.prefs.note)
	}
	data, ok, err := sysReadSettingsForTest()
	if err != nil || !ok {
		t.Fatalf("read settings: %v ok=%v", err, ok)
	}
	saved, err := store.Parse(data)
	if err != nil || saved.TabWidth != "equal" {
		t.Fatalf("saved = %+v err=%v", saved, err)
	}
	// Validation keeps the draft and shows the banner.
	w.settings.Font.Size = 500
	clickSetting(t, s, w, locales.Save())
	if w.prefs.validation == "" || !s.HasText("font.size") {
		t.Fatalf("validation = %q", w.prefs.validation)
	}
	if w.settings.Font.Size != 500 {
		t.Fatal("draft lost after validation failure")
	}
	data, _, _ = sysReadSettingsForTest()
	saved, _ = store.Parse(data)
	if saved.Font.Size == 500 {
		t.Fatal("invalid draft was written")
	}
	w.settings.Font.Size = cfg.Font.Size
	clickSetting(t, s, w, locales.Save())
	if w.prefs.validation != "" || w.prefs.note != locales.Saved() {
		t.Fatalf("valid save: validation=%q note=%q", w.prefs.validation, w.prefs.note)
	}
	// An external change refuses a save and is picked up by Discard.
	external := saved.Clone()
	external.Language = "en"
	external.TabWidth = "compact"
	data, _ = store.Marshal(external)
	if err := writeSettingsForTest(data); err != nil {
		t.Fatal(err)
	}
	// Clean draft: reload adopts the external file.
	w.reload()
	if w.settings.TabWidth != "compact" || w.prefs == nil {
		t.Fatalf("clean reload: %q prefs=%v", w.settings.TabWidth, w.prefs != nil)
	}
	// Dirty draft: reload leaves it alone and save refuses to overwrite.
	clickOption(t, s, w, locales.TabWidth(), locales.AllTheSame())
	external2 := external.Clone()
	external2.Font.Size = 21
	data, _ = store.Marshal(external2)
	if err := writeSettingsForTest(data); err != nil {
		t.Fatal(err)
	}
	w.reload()
	if w.settings.TabWidth != "equal" {
		t.Fatalf("dirty draft overwritten by reload: %q", w.settings.TabWidth)
	}
	clickSetting(t, s, w, locales.Save())
	if w.prefs.note != locales.SettingsChangedNote() {
		t.Fatalf("stale save note = %q", w.prefs.note)
	}
	data, _, _ = sysReadSettingsForTest()
	disk, _ := store.Parse(data)
	if disk.Font.Size != 21 {
		t.Fatal("stale save overwrote external file")
	}
	clickSetting(t, s, w, locales.Discard())
	if w.settings.Font.Size != 21 || w.settings.TabWidth != "compact" {
		t.Fatalf("discard: size=%v tabWidth=%q", w.settings.Font.Size, w.settings.TabWidth)
	}
}

func TestSettingsSavePreservesUnknownKeys(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	raw := `{"tabWidth":"compact","future":{"x":1}}`
	if err := writeSettingsForTest([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	parsed, err := parseSettings([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	w, s := openTest(t, parsed)
	w.settingsData = []byte(raw)
	s.ClickLabel(locales.Settings())
	s.Frame()
	clickOption(t, s, w, locales.TabWidth(), locales.AllTheSame())
	clickSetting(t, s, w, locales.Save())
	data, _, _ := sysReadSettingsForTest()
	if !strings.Contains(string(data), "future") || !strings.Contains(string(data), `"equal"`) {
		t.Fatalf("unknown key lost:\n%s", data)
	}
}

func TestParseSettingsKeepsNamedTheme(t *testing.T) {
	s, err := parseSettings([]byte(`{"theme":"Nord","colorScheme":"Campbell"}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Theme != "Nord" || s.ColorScheme != "Campbell" {
		t.Fatalf("theme=%q scheme=%q", s.Theme, s.ColorScheme)
	}
	s, err = parseSettings([]byte(`{"theme":"not a scheme"}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Theme != "dark" {
		t.Fatalf("unknown theme = %q", s.Theme)
	}
}

func TestSettingsGPUAccelerationFieldSearchAndSave(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("VIVA_SOFTWARE_RENDERING", "")
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)
	if err := s.ClickLabel(locales.Settings()); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	clickSetting(t, s, w, locales.Appearance())
	if _, ok := settingNode(s, locales.GpuAcceleration()); !ok {
		t.Fatalf("appearance page lacks GPU acceleration field")
	}
	for _, query := range []string{"gpu", "gpuAcceleration", "accelerat", "加速", "显卡", "内存"} {
		hits := searchSettingsIndex(query)
		if len(hits) == 0 || hits[0].key != "gpuAcceleration" {
			t.Fatalf("search %q = %+v, want gpuAcceleration first", query, hits)
		}
	}
	clickOption(t, s, w, locales.GpuAcceleration(), locales.GpuOff())
	if w.settings.GPUAcceleration != "off" {
		t.Fatalf("draft gpuAcceleration = %q, want off", w.settings.GPUAcceleration)
	}
	if got := os.Getenv("VIVA_SOFTWARE_RENDERING"); got != "" {
		t.Fatalf("draft changed the live environment: %q", got)
	}
	clickSetting(t, s, w, locales.Save())
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	data, ok, err := sys.ReadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !ok || !strings.Contains(string(data), `"gpuAcceleration": "off"`) {
		t.Fatalf("saved settings = %q, want gpuAcceleration off", data)
	}
	parsed, err := store.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.GPUAcceleration != "off" {
		t.Fatalf("saved gpuAcceleration = %q, want off", parsed.GPUAcceleration)
	}
	if got := os.Getenv("VIVA_SOFTWARE_RENDERING"); got != "" {
		t.Fatalf("saving changed the live environment: %q", got)
	}
}
