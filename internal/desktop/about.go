package desktop

import (
	"log"
	"runtime/debug"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/cli"
	"vivaterm/internal/fault"
	"vivaterm/internal/sys"
	"vivaterm/locales"
)

const projectPage = "https://github.com/KiLiMe/vivaterm"

type aboutState struct {
	version, revision, framework, goVer, platform string
	portable                                      bool
	terminalKind, terminalPath                    string
	settingsPath, logPath                         string
	project, note, transparency                   string
}

func (w *Window) openAbout() {
	w.dismiss()
	w.closeExclusive()
	w.clearHeldKeys()
	self := cli.About()
	consoleKind, consolePath := consoleSource()
	w.about = &aboutState{
		version:      self.Label(),
		revision:     self.Revision,
		framework:    frameworkVersion(),
		goVer:        self.Go,
		platform:     self.Platform,
		portable:     sys.Portable(),
		terminalKind: consoleKind,
		terminalPath: consolePath,
		settingsPath: pathOf(sys.SettingsPath),
		logPath:      pathOf(sys.LogPath),
		project:      projectPage,
	}
	w.inv.Invalidate()
}

// consoleSource names where the terminals' console comes from, as the About
// dialog words it.
func consoleSource() (kind, path string) {
	kind, path = "inherent", ""
	dll, fromEnv, err := sys.ConPTYLibrary()
	switch {
	case err != nil:
	case fromEnv:
		kind, path = "env", dll
	default:
		kind, path = "app", dll
	}
	return
}

func pathOf(fn func() (string, error)) string {
	p, err := fn()
	if err != nil {
		return ""
	}
	return p
}

// frameworkVersion is the Viva version the program was built with, read from
// the build's module list so that an upgrade cannot leave a stale string.
func frameworkVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/vivaui/viva" && dep.Version != "" && dep.Version != "(devel)" {
				return dep.Version
			}
		}
	}
	return "v0.7.2"
}

func (w *Window) closeAbout() {
	w.about = nil
	w.focus = 0
	w.inv.Invalidate()
}

func (w *Window) openProjectPage() {
	if w.about == nil {
		return
	}
	if err := app.OpenURL(w.about.project); err != nil {
		line := fault.Line(fault.OpenLink, err.Error())
		log.Printf("vivaterm: %s", line)
		w.about.note = locales.ErrOpenLink(line)
	}
	w.inv.Invalidate()
}

func (w *Window) drawAbout(c *gfx.Canvas, size gfx.Size) {
	a := w.about
	if a == nil {
		return
	}
	t := w.chrome()
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	screen := gfx.Rect{Width: size.Width, Height: size.Height}
	c.Fill(screen, w.scrim(.56))
	c.HitWithOptions(aboutID("backdrop"), screen, locales.About(), gfx.HitOptions{SkipFocus: true, Backdrop: true})
	if c.Clicked(aboutID("backdrop")) {
		w.closeAbout()
		c.RequestFrame()
		return
	}
	width := min(size.Width-24, float32(420))
	if w.transparencyInactive() {
		a.transparency = locales.AboutTransparencyInactive()
	} else {
		a.transparency = ""
	}
	lines := aboutLines(a)
	height := float32(120)
	for _, line := range lines {
		if line.path != "" {
			height += 36
		} else {
			height += 22
		}
	}
	if a.note != "" {
		height += 20
	}
	height += 48
	x, y := (size.Width-width)/2, max((size.Height-height)/2, float32(16))
	box := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	c.HitWithOptions(aboutID("card"), box, "", gfx.HitOptions{SkipFocus: true})
	c.Rounded(box, 10, t.card)
	c.RoundedBorder(box, 10, 1, t.border, t.card)
	cy := y + 18
	c.Label("vivaterm", gfx.Rect{X: x + 22, Y: cy, Width: width - 44, Height: 28}, gfx.TextStyle{Size: 20, Weight: 600, Color: t.text})
	cy += 28
	c.Label(a.version, gfx.Rect{X: x + 22, Y: cy, Width: width - 44, Height: 18}, gfx.TextStyle{Size: 12, Color: t.muted})
	cy += 24
	for _, line := range lines {
		if line.path != "" {
			if line.label != "" {
				c.Label(line.label, gfx.Rect{X: x + 22, Y: cy, Width: width - 44, Height: 16}, gfx.TextStyle{Size: 12, Color: t.muted})
				cy += 18
			}
			c.LabelOrEllipsis(line.path, gfx.Rect{X: x + 22, Y: cy, Width: width - 44, Height: 16}, gfx.TextStyle{Size: 11, Color: t.text})
			cy += 18
			continue
		}
		c.Label(line.label, gfx.Rect{X: x + 22, Y: cy, Width: width/2 - 12, Height: 18}, gfx.TextStyle{Size: 12, Color: t.muted})
		c.LabelOrEllipsis(line.value, gfx.Rect{X: x + width/2 - 8, Y: cy, Width: width/2 - 14, Height: 18}, gfx.TextStyle{Size: 12, Color: t.text})
		cy += 22
	}
	if a.note != "" {
		c.LabelOrEllipsis(a.note, gfx.Rect{X: x + 22, Y: cy, Width: width - 44, Height: 18}, gfx.TextStyle{Size: 11, Color: t.danger})
		cy += 20
	}
	by := y + height - 44
	project := gfx.Rect{X: x + width - 230, Y: by, Width: 110, Height: 32}
	closeBtn := gfx.Rect{X: x + width - 112, Y: by, Width: 96, Height: 32}
	if aboutButton(c, t, aboutID("project"), project, locales.ProjectPage(), false) {
		w.openProjectPage()
		c.RequestFrame()
	}
	if aboutButton(c, t, aboutID("close"), closeBtn, locales.Close(), true) {
		w.closeAbout()
		c.RequestFrame()
	}
}

type aboutLineRow struct{ label, value, path string }

func aboutLines(a *aboutState) []aboutLineRow {
	var lines []aboutLineRow
	add := func(label, value string) {
		if value != "" {
			lines = append(lines, aboutLineRow{label: label, value: value})
		}
	}
	add(locales.AboutCommit(), a.revision)
	add(locales.AboutViva(), a.framework)
	add(locales.AboutRuntime(), strings.TrimSpace(a.goVer+" "+a.platform))
	mode := locales.AboutModeInstalled()
	if a.portable {
		mode = locales.AboutModePortable()
	}
	add(locales.AboutMode(), mode)
	add(locales.AboutTransparency(), a.transparency)
	term := locales.AboutTerminalInherent()
	switch a.terminalKind {
	case "app":
		term = locales.AboutTerminalApp()
	case "env":
		term = locales.AboutTerminalEnv()
	}
	add(locales.AboutTerminal(), term)
	if a.terminalPath != "" {
		lines = append(lines, aboutLineRow{path: a.terminalPath})
	}
	add(locales.License(), "MIT")
	add(locales.ProjectPage(), projectShown(a.project))
	if a.settingsPath != "" {
		lines = append(lines, aboutLineRow{label: locales.AboutSettings(), path: a.settingsPath})
	}
	if a.logPath != "" {
		lines = append(lines, aboutLineRow{label: locales.AboutLog(), path: a.logPath})
	}
	return lines
}

func projectShown(project string) string {
	for _, scheme := range []string{"https://", "http://"} {
		if rest, ok := strings.CutPrefix(project, scheme); ok {
			return rest
		}
	}
	return project
}

func aboutID(name string) gfx.ID { return scopedID(aboutScope, name) }
func aboutButton(c *gfx.Canvas, t chrome, id gfx.ID, r gfx.Rect, title string, primary bool) bool {
	c.HitWithOptions(id, r, title, gfx.HitOptions{Role: gfx.RoleButton})
	fill, ink := t.hover, t.text
	if primary {
		fill, ink = t.accent, t.accentText
	}
	if c.Hovered() == id {
		fill = fill.Mix(ink, .15)
	}
	c.Rounded(r, 5, fill)
	c.LabelCenter(title, r, gfx.TextStyle{Size: 13, Weight: 500, Color: ink})
	return c.Clicked(id)
}
