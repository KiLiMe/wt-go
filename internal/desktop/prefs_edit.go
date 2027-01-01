package desktop

import (
	"fmt"
	"log"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"

	"vivaterm/internal/action"
	"vivaterm/internal/fault"
	"vivaterm/internal/palette"
	"vivaterm/internal/profile"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/locales"
)

type textEditor struct {
	ed   *text.Editor
	last string
}

func (p *preferences) editorFor(key, initial string) *text.Editor {
	if p.editors == nil {
		p.editors = map[string]*textEditor{}
	}
	if e, ok := p.editors[key]; ok {
		return e.ed
	}
	ed := text.NewEditor(initial)
	p.editors[key] = &textEditor{ed: ed, last: initial}
	return ed
}

func (p *preferences) resetEditor(key string) {
	delete(p.editors, key)
	delete(p.fieldByID, prefsID(key))
}

func (w *Window) resetEditor(key string) {
	if w.prefs != nil {
		w.prefs.resetEditor(key)
	}
}

func (w *Window) resetEditors() {
	if w.prefs != nil {
		w.prefs.resetEditors()
	}
}

func (p *preferences) resetEditors() {
	p.editors = map[string]*textEditor{}
	p.fieldByID = map[gfx.ID]string{}
}

func (p *preferences) resetProfileEditors() {
	for key := range p.editors {
		if strings.HasPrefix(key, "profile.") {
			delete(p.editors, key)
		}
	}
}

// syncEditors copies what the text fields hold into the live settings and the
// page's filters, reporting whether anything changed. It runs before each
// paint and before a save, so a keystroke that has only reached the editor is
// never lost.
func (w *Window) syncEditors() bool {
	p := w.prefs
	if p == nil {
		return false
	}
	changed := false
	update := func(key string, dst *string, live bool) {
		e, ok := p.editors[key]
		if !ok {
			return
		}
		v := e.ed.String()
		if v == e.last {
			return
		}
		e.last = v
		if *dst != v {
			*dst = v
			if live {
				changed = true
			}
		}
	}
	update("search", &p.search, false)
	update("scheme.search", &p.schemeFilter, false)
	update("key.search", &p.keyFilter, false)
	update("profile.search", &p.profileFilter, false)
	update("startDirectory", &w.settings.StartDirectory, true)
	update("font.family", &w.settings.Font.Family, true)
	for i := range w.settings.Profiles {
		pr := &w.settings.Profiles[i]
		if pr.ID != p.editingID {
			continue
		}
		update("profile.name", &pr.Name, true)
		update("profile.command", &pr.Command, true)
		update("profile.dir", &pr.Dir, true)
		update("profile.color", &pr.Color, true)
		if e, ok := p.editors["profile.glyph"]; ok {
			v := e.ed.String()
			if v != e.last {
				e.last = v
				if g := profile.Glyph(v); g != "" {
					if pr.Icon != g {
						pr.Icon = g
						changed = true
					}
				} else if profile.IconKey(pr.Icon) == "" {
					// Emptying the character box keeps the shape the profile
					// held before the character replaced it, as the legacy page
					// did; a profile that held no shape goes back to its
					// command's mark.
					if pr.Icon != p.editingShape {
						pr.Icon = p.editingShape
						changed = true
					}
				}
			}
		}
		for n := range pr.Args {
			key := "profile.arg." + strconv.Itoa(n)
			e, ok := p.editors[key]
			if !ok {
				continue
			}
			v := e.ed.String()
			if v == e.last {
				continue
			}
			e.last = v
			if pr.Args[n] != v {
				pr.Args[n] = v
				changed = true
			}
		}
		break
	}
	return changed
}

func (w *Window) currentProfile() *store.Profile {
	if w.prefs == nil {
		return nil
	}
	for i := range w.settings.Profiles {
		if w.settings.Profiles[i].ID == w.prefs.editingID {
			return &w.settings.Profiles[i]
		}
	}
	return nil
}

func (w *Window) profileByID(id string) *store.Profile {
	for i := range w.settings.Profiles {
		if w.settings.Profiles[i].ID == id {
			return &w.settings.Profiles[i]
		}
	}
	return nil
}

func (w *Window) selectFirstProfile() {
	p := w.prefs
	if p == nil {
		return
	}
	if len(w.settings.Profiles) == 0 {
		p.editingID = ""
		p.editingShape = ""
		return
	}
	p.editingID = w.settings.Profiles[0].ID
	p.resetProfileEditors()
	w.syncEditingShape()
}

func (w *Window) selectProfile(id string) {
	p := w.prefs
	if p == nil {
		return
	}
	if w.profileByID(id) == nil {
		return
	}
	p.editingID = id
	p.page = pageProfiles
	p.resetProfileEditors()
	w.syncEditingShape()
	w.inv.Invalidate()
}

// syncEditingShape remembers the preset the profile being edited holds, before
// a typed character replaces it, so clearing the character box can restore it.
func (w *Window) syncEditingShape() {
	p := w.prefs
	if p == nil {
		return
	}
	p.editingShape = ""
	if pr := w.currentProfile(); pr != nil {
		p.editingShape = profile.IconKey(pr.Icon)
	}
}

func (w *Window) newProfileID() string {
	for n := 1; ; n++ {
		id := "profile-" + strconv.Itoa(n)
		if w.profileByID(id) == nil {
			return id
		}
	}
}

func (w *Window) addProfile() {
	p := w.prefs
	if p == nil {
		return
	}
	pr := store.Profile{ID: w.newProfileID(), Name: locales.NewProfile()}
	w.settings.Profiles = append(w.settings.Profiles, pr)
	p.profileFilter = ""
	p.resetEditor("profile.search")
	p.editingID = pr.ID
	p.resetProfileEditors()
	p.editingShape = ""
	p.page = pageProfiles
	w.apply(w.settings)
}

func (w *Window) duplicateProfile(id string) {
	p := w.prefs
	if p == nil {
		return
	}
	src := w.profileByID(id)
	if src == nil {
		return
	}
	copyProfile := *src
	copyProfile.ID = w.newProfileID()
	copyProfile.Name = src.Name + " " + locales.CopySuffix()
	copyProfile.Discovered = false
	copyProfile.Args = append([]string(nil), src.Args...)
	w.settings.Profiles = append(w.settings.Profiles, copyProfile)
	p.profileFilter = ""
	p.resetEditor("profile.search")
	p.editingID = copyProfile.ID
	p.resetProfileEditors()
	w.syncEditingShape()
	p.page = pageProfiles
	w.apply(w.settings)
}

func (w *Window) removeProfile(id string) {
	p := w.prefs
	if p == nil {
		return
	}
	pr := w.profileByID(id)
	if pr == nil {
		return
	}
	if pr.Discovered {
		// A discovered shell is found again on the next start, so hiding it is
		// the only removal that holds.
		pr.Hidden = true
	} else {
		out := w.settings.Profiles[:0]
		for _, q := range w.settings.Profiles {
			if q.ID != id {
				out = append(out, q)
			}
		}
		w.settings.Profiles = out
	}
	if p.editingID == id {
		w.selectFirstProfile()
	}
	p.resetProfileEditors()
	w.apply(w.settings)
}

func (w *Window) hideProfile(id string) {
	if pr := w.profileByID(id); pr != nil {
		pr.Hidden = true
		w.apply(w.settings)
	}
}

func discoverFound() []profile.Found {
	var found []profile.Found
	for _, sh := range sys.Discover() {
		found = append(found, profile.Found{ID: sh.ID, Command: sh.Command, Args: sh.Args})
	}
	return found
}

func (w *Window) probeShells() []profile.Found { return discoverFound() }

// profilesFromFound is the profiles a first launch writes into settings.json:
// every discovered shell as a built-in profile in probe order.
func profilesFromFound(found []profile.Found) []store.Profile {
	out := make([]store.Profile, 0, len(found))
	for _, f := range found {
		out = append(out, store.Profile{
			ID:         f.ID,
			Name:       profile.Name(f.ID, f.Command),
			Command:    f.Command,
			Args:       append([]string(nil), f.Args...),
			Color:      profile.Color(f.ID),
			Discovered: true,
		})
	}
	return out
}

func (w *Window) resetProfile(id string) {
	p := w.prefs
	if p == nil {
		return
	}
	pr := w.profileByID(id)
	if pr == nil || !pr.Discovered {
		return
	}
	found := w.probeShells()
	var match profile.Found
	ok := false
	for _, f := range found {
		if f.ID == id {
			match, ok = f, true
			break
		}
	}
	if !ok {
		pr.Hidden = true
		p.resetProfileEditors()
		p.note = locales.ResetProfileGone(pr.Name)
		w.apply(w.settings)
		return
	}
	reset := profile.Reset(*pr, match)
	*pr = reset
	p.resetProfileEditors()
	w.syncEditingShape()
	p.note = locales.ResetProfileDone(pr.Name)
	w.apply(w.settings)
}

func (w *Window) setProfileIcon(id, mark string) {
	pr := w.profileByID(id)
	if pr == nil || w.prefs == nil {
		return
	}
	pr.Icon = mark
	w.prefs.resetEditor("profile.glyph")
	if key := profile.IconKey(mark); key != "" {
		w.prefs.editingShape = key
	} else {
		w.prefs.editingShape = ""
	}
	w.apply(w.settings)
}

// withKeys replaces an action's bindings in place, keeping the order of the
// file so a person reading it does not see the list reshuffle.
func (w *Window) withKeys(actionID string, keys []store.Keybinding) {
	out := make([]store.Keybinding, 0, len(w.settings.Keybindings)+len(keys))
	placed := false
	for _, kb := range w.settings.Keybindings {
		if kb.Action != actionID {
			out = append(out, kb)
			continue
		}
		if !placed {
			out = append(out, keys...)
			placed = true
		}
	}
	if !placed {
		out = append(out, keys...)
	}
	w.settings.Keybindings = out
	w.inv.Invalidate()
}

func (w *Window) setKeybinding(actionID, key string) {
	if key != "" {
		w.withKeys(actionID, []store.Keybinding{{Key: key, Action: actionID}})
	}
	if w.prefs != nil {
		w.prefs.recording = ""
	}
}

func (w *Window) removeKeybinding(actionID string) {
	w.withKeys(actionID, nil)
	if w.prefs != nil {
		w.prefs.recording = ""
	}
}

func (w *Window) resetKeybinding(actionID string) {
	var keys []store.Keybinding
	for _, kb := range store.DefaultKeybindings() {
		if kb.Action == actionID {
			keys = append(keys, kb)
		}
	}
	w.withKeys(actionID, keys)
	if w.prefs != nil {
		w.prefs.recording = ""
	}
}

func (w *Window) resetKeybindings() {
	w.settings.Keybindings = store.DefaultKeybindings()
	if w.prefs != nil {
		w.prefs.recording = ""
	}
	w.inv.Invalidate()
}

func keysOf(all []store.Keybinding, id string) []string {
	var out []string
	for _, kb := range all {
		if kb.Action == id {
			out = append(out, kb.Key)
		}
	}
	return out
}

// normalizeChord writes a keybinding in the canonical form chord produces,
// so "alt+shift+right" and "shift+alt+right" are the same key for change and
// conflict detection.
func normalizeChord(s string) string {
	if norm, _, ok := parseChord(s); ok {
		return norm
	}
	return strings.ToLower(strings.TrimSpace(s))
}

func sameKeySet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x := make([]string, len(a))
	y := make([]string, len(b))
	for i := range a {
		x[i] = normalizeChord(a[i])
	}
	for i := range b {
		y[i] = normalizeChord(b[i])
	}
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

func (w *Window) actionChanged(id string) bool {
	a, ok := action.Lookup(id)
	if !ok {
		return true
	}
	return !sameKeySet(a.Keys, keysOf(w.settings.Keybindings, id))
}

func (w *Window) keyClashes() map[string]int {
	seen := map[string]int{}
	out := map[string]int{}
	for _, kb := range w.settings.Keybindings {
		if kb.Key == "" {
			continue
		}
		key := normalizeChord(kb.Key)
		seen[key]++
		if seen[key] > 1 {
			out[key] = seen[key]
		}
	}
	return out
}

// schemeList returns the color scheme names the appearance page lists, in the
// order custom, builtin, Ghostty, cached until the custom list changes.
func (w *Window) schemeList() []string {
	p := w.prefs
	if p == nil {
		return palette.Names(w.settings)
	}
	if p.schemeNames == nil {
		p.schemeNames = palette.Names(w.settings)
	}
	return p.schemeNames
}

func (w *Window) schemeSwatch(name string) (bg, fg gfx.Color) {
	p := w.prefs
	if p == nil {
		return gfx.Color{}, gfx.Color{}
	}
	if p.schemeSwatches == nil {
		p.schemeSwatches = map[string]schemeSwatch{}
	}
	key := strings.ToLower(name)
	if sw, ok := p.schemeSwatches[key]; ok {
		return sw.bg, sw.fg
	}
	colors, ok := palette.ResolveNamed(w.settings, name)
	if !ok {
		return w.chrome().surface, w.chrome().muted
	}
	sw := schemeSwatch{bg: gfx.RGB24(colors.Background), fg: gfx.RGB24(colors.Foreground)}
	p.schemeSwatches[key] = sw
	return sw.bg, sw.fg
}

func (w *Window) clearSchemeCache() {
	if w.prefs != nil {
		w.prefs.schemeNames = nil
		w.prefs.schemeSwatches = nil
	}
}

const customSuffix = " (custom"

func schemeBaseName(name string) string {
	for {
		i := strings.LastIndex(name, customSuffix)
		if i <= 0 {
			return name
		}
		rest := strings.TrimSpace(strings.TrimSuffix(name[i+len(customSuffix):], ")"))
		if rest != "" && !digits(rest) {
			return name
		}
		name = name[:i]
	}
}

func (w *Window) customSchemeName(base string) string {
	name := base + customSuffix + ")"
	for i := 2; w.schemeNamed(name); i++ {
		name = base + customSuffix + " " + strconv.Itoa(i) + ")"
	}
	return name
}

func (w *Window) schemeNamed(name string) bool {
	for _, s := range w.settings.Schemes {
		if strings.EqualFold(s.Name, name) {
			return true
		}
	}
	return false
}

func hexOf(c uint32) string { return fmt.Sprintf("#%06x", c&0xffffff) }

func (w *Window) pickScheme(name string) {
	w.settings.ColorScheme = name
	w.apply(w.settings)
	w.inv.Invalidate()
}

func (w *Window) copyScheme() {
	p := w.prefs
	colors, ok := palette.ResolveNamed(w.settings, w.settings.ColorScheme)
	if !ok {
		return
	}
	sc := store.Scheme{
		Name:       w.customSchemeName(schemeBaseName(w.settings.ColorScheme)),
		Background: hexOf(colors.Background),
		Foreground: hexOf(colors.Foreground),
		Cursor:     hexOf(colors.Cursor),
		Selection:  hexOf(colors.Selection),
		Palette:    make([]string, 16),
	}
	for i := range sc.Palette {
		sc.Palette[i] = hexOf(colors.Palette[i])
	}
	w.settings.Schemes = append(w.settings.Schemes, sc)
	w.settings.ColorScheme = sc.Name
	w.clearSchemeCache()
	if p != nil {
		p.note = locales.SchemeCopied()
	}
	w.apply(w.settings)
}

func (w *Window) removeScheme(name string) {
	out := w.settings.Schemes[:0]
	removed := false
	for _, s := range w.settings.Schemes {
		if strings.EqualFold(s.Name, name) {
			removed = true
			continue
		}
		out = append(out, s)
	}
	if !removed {
		return
	}
	w.settings.Schemes = out
	if strings.EqualFold(w.settings.ColorScheme, name) {
		w.settings.ColorScheme = w.schemeAfterRemoving(name)
	}
	w.clearSchemeCache()
	if w.prefs != nil {
		w.prefs.note = locales.SchemeRemoved()
	}
	w.apply(w.settings)
}

func (w *Window) schemeAfterRemoving(name string) string {
	for _, candidate := range []string{schemeBaseName(name), store.Default().ColorScheme} {
		if _, ok := palette.ResolveNamed(w.settings, candidate); ok {
			return candidate
		}
	}
	return store.Default().ColorScheme
}

// popup opens a select menu above the page. The options are rebuilt by the
// page every frame, so a popup stays attached to the control it belongs to.
func (w *Window) openPopup(p *prefsPopup) {
	w.prefs.popup = p
}

func (w *Window) pickPopup(value string) {
	p := w.prefs
	if p == nil {
		return
	}
	popup := p.popup
	if popup == nil {
		return
	}
	switch popup.kind {
	case "language":
		w.settings.Language = value
		w.apply(w.settings)
	case "defaultProfile":
		w.settings.DefaultProfile = value
		w.apply(w.settings)
	case "theme":
		w.settings.Theme = value
		w.apply(w.settings)
	case "gpuAcceleration":
		// Viva reads the software-rendering switch when it creates the
		// window, so the draft only records the choice for the next start.
		w.settings.GPUAcceleration = value
	case "paddingColor":
		w.settings.PaddingColor = value
	case "cursorShape":
		w.settings.CursorShape = value
	case "rightClick":
		w.settings.RightClick = value
		w.apply(w.settings)
	case "clipboardRead":
		w.settings.ClipboardRead = value
	case "clipboardWrite":
		w.settings.ClipboardWrite = value
	case "confirmClose":
		w.settings.ConfirmClose = store.Confirm(value)
		w.apply(w.settings)
	case "tabWidth":
		w.settings.TabWidth = value
	case "newTabPosition":
		w.settings.NewTabPosition = value
	case "fontWeight":
		if n, err := strconv.Atoi(value); err == nil {
			w.settings.Font.Weight = n
			w.apply(w.settings)
		}
	case "fontFamily":
		rest := store.FontNames(w.settings.Font.Family)
		kept := make([]string, 0, len(rest)+1)
		kept = append(kept, value)
		for _, f := range rest {
			if !strings.EqualFold(f, value) {
				kept = append(kept, f)
			}
		}
		w.settings.Font.Family = strings.Join(kept, ", ")
		p.resetEditor("font.family")
		w.apply(w.settings)
	}
	w.inv.Invalidate()
}

func (w *Window) scrollPopup() {
	p := w.prefs
	if p == nil || p.popup == nil {
		return
	}
	const rows = 10
	if p.popup.selected < p.popup.scroll {
		p.popup.scroll = p.popup.selected
	}
	if p.popup.selected >= p.popup.scroll+rows {
		p.popup.scroll = p.popup.selected - rows + 1
	}
	if maxScroll := max(0, len(p.popup.options)-rows); p.popup.scroll > maxScroll {
		p.popup.scroll = maxScroll
	}
	if p.popup.scroll < 0 {
		p.popup.scroll = 0
	}
}

// ensureSettingsFile writes the live settings when no settings.json exists,
// so a file manager open is never a dead end.
func (w *Window) ensureSettingsFile() error {
	if _, ok, err := sys.ReadSettings(); err != nil {
		return err
	} else if ok {
		return nil
	}
	data, err := store.Marshal(w.settings)
	if err != nil {
		return err
	}
	if err := sys.WriteSettings(data); err != nil {
		return err
	}
	w.settingsData = data
	if w.prefs != nil {
		w.prefs.baseData = data
		w.prefs.base = w.settings.Clone()
	}
	return nil
}

func (w *Window) openSettingsFile() {
	path, err := sys.SettingsPath()
	if err != nil {
		w.setNote(err.Error())
		return
	}
	if err := w.ensureSettingsFile(); err != nil {
		line := fault.Line(fault.SettingsWrite, err.Error())
		log.Printf("vivaterm: %s", line)
		w.setNote(locales.ErrSettings(line))
		return
	}
	if err := app.OpenPath(path); err != nil {
		line := fault.Line(fault.OpenFile, err.Error())
		log.Printf("vivaterm: %s", line)
		w.setNote(locales.ErrOpenFile(line))
	}
}

func (w *Window) openSettingsFolder() {
	dir, err := sys.ConfigDir()
	if err != nil {
		w.setNote(err.Error())
		return
	}
	w.openFolder(dir)
}

func (w *Window) openProgramFolder() {
	path, err := sys.Executable()
	if err != nil {
		w.setNote(err.Error())
		return
	}
	w.openFolder(filepath.Dir(path))
}

func (w *Window) openFolder(dir string) {
	if err := app.RevealPath(dir); err != nil {
		line := fault.Line(fault.OpenFolder, err.Error())
		log.Printf("vivaterm: %s", line)
		w.setNote(locales.ErrOpenFolder(line))
	}
}

func (w *Window) askAdvanced(kind string) {
	switch kind {
	case "rediscover":
		w.ask(question{title: locales.ConfirmProbeTitle(), body: locales.ConfirmProbeText(), yes: locales.Probe(), accept: w.rediscover})
	case "reset":
		w.ask(question{title: locales.ConfirmDeleteTitle(), body: locales.ConfirmDeleteText(), yes: locales.DeleteAndRestart(), accept: w.resetSettings})
	}
}

// rediscover re-probes the machine and updates discovered profiles while
// keeping the names, colors and directories a person chose, then writes the
// settings the way the legacy window did.
func (w *Window) rediscover() {
	found := w.probeShells()
	changed := w.adoptShells(found)
	w.found = found
	w.device = profile.Device(found)
	w.profiles = profile.Resolve(w.settings.Profiles, w.found)
	if w.prefs != nil {
		w.prefs.resetProfileEditors()
	}
	note := locales.ProbeSameNote()
	if changed {
		note = locales.ProbedNote()
		if err := w.save(); err != nil {
			w.setNote(note)
			w.inv.Invalidate()
			return
		}
	}
	w.setNote(note)
	w.inv.Invalidate()
}

func (w *Window) adoptShells(found []profile.Found) bool {
	byID := make(map[string]profile.Found, len(found))
	for _, f := range found {
		byID[f.ID] = f
	}
	changed := false
	have := make(map[string]bool, len(w.settings.Profiles))
	for i := range w.settings.Profiles {
		p := &w.settings.Profiles[i]
		have[p.ID] = true
		if !p.Discovered {
			continue
		}
		f, ok := byID[p.ID]
		if !ok {
			if !p.Hidden {
				p.Hidden = true
				changed = true
			}
			continue
		}
		if p.Command != f.Command || !sameStringSlice(p.Args, f.Args) || p.Hidden {
			p.Command, p.Args, p.Hidden = f.Command, append([]string(nil), f.Args...), false
			changed = true
		}
	}
	at := 0
	for i, p := range w.settings.Profiles {
		if p.Discovered {
			at = i + 1
		}
	}
	var added []store.Profile
	for _, f := range found {
		if have[f.ID] {
			continue
		}
		have[f.ID] = true
		added = append(added, store.Profile{
			ID: f.ID, Name: profile.Name(f.ID, f.Command), Command: f.Command,
			Args: append([]string(nil), f.Args...), Color: profile.Color(f.ID), Discovered: true,
		})
	}
	if len(added) > 0 {
		list := make([]store.Profile, 0, len(w.settings.Profiles)+len(added))
		list = append(list, w.settings.Profiles[:at]...)
		list = append(list, added...)
		list = append(list, w.settings.Profiles[at:]...)
		w.settings.Profiles = list
		changed = true
	}
	return changed
}

func sameStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (w *Window) resetSettings() {
	if err := sys.RemoveSettings(); err != nil {
		line := fault.Line(fault.SettingsGone, err.Error())
		log.Printf("vivaterm: %s", line)
		w.setNote(locales.ErrDeleteSettings(line))
		return
	}
	relaunch := w.relaunch
	if relaunch == nil {
		relaunch = sys.Relaunch
	}
	if err := relaunch(); err != nil {
		line := fault.Line(fault.Relaunch, err.Error())
		log.Printf("vivaterm: %s", line)
		w.setNote(locales.ErrRelaunch(line))
		return
	}
	if w.CloseWindow != nil {
		w.CloseWindow()
	}
}
