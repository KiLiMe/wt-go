package cli

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/diagnostics"

	"vivaterm/internal/fault"
	"vivaterm/internal/sys"
)

func fullLinuxReport() *sys.LinuxReport {
	libs := []sys.LinuxLibrary{
		{Name: "XCB", Soname: "libxcb.so.1", Required: true, Present: true, Detail: "found"},
		{Name: "Pango", Soname: "libpango-1.0.so.0", Required: true, Present: true, Detail: "found"},
		{Name: "PangoCairo", Soname: "libpangocairo-1.0.so.0", Required: true, Present: true, Detail: "found"},
		{Name: "Cairo", Soname: "libcairo.so.2", Required: true, Present: true, Detail: "found"},
		{Name: "GObject", Soname: "libgobject-2.0.so.0", Required: true, Present: true, Detail: "found"},
		{Name: "fontconfig", Soname: "libfontconfig.so.1", Required: true, Present: true, Detail: "found"},
		{Name: "GTK3", Soname: "libgtk-3.so.0", Required: false, Present: true, Detail: "found"},
		{Name: "Vulkan", Soname: "libvulkan.so.1", Required: false, Present: true, Detail: "found"},
	}
	return &sys.LinuxReport{
		SessionType:      "x11",
		X11Display:       true,
		Backend:          "xcb",
		BackendDetail:    "the X11/XWayland session selects the XCB backend",
		Libraries:        libs,
		CJKFontNote:      "CJK font coverage was not tested; fontconfig is present, verify installed CJK fonts with: fc-list :lang=zh",
		RendererHint:     "auto: hardware Vulkan when usable, otherwise CPU fallback; diag cannot confirm the renderer a running window actually selected",
		TransparencyNote: "diag cannot observe the running compositor or whether a window's transparency is active; this application logs 'vivaterm: transparency active/inactive' transitions to vivaterm.log (an application log, not a Viva diagnostic)",
	}
}

func reportWithLinux(linux *sys.LinuxReport) Report {
	return Report{
		Version:  "1.0.0",
		Platform: "linux/amd64",
		Settings: SettingsReport{Path: "/home/u/.config/vivaterm/settings.json"},
		Native:   NativeReport{Path: "libghostty-vt.so", Found: true},
		Profiles: []ProfileReport{{ID: "sh", Command: "/bin/sh", Available: true}},
		Linux:    linux,
	}
}

func checkFor(r Report, code fault.Code) Check {
	for _, c := range checks(r) {
		if c.Code == code {
			return c
		}
	}
	return Check{}
}

func TestLinuxChecksPass(t *testing.T) {
	r := reportWithLinux(fullLinuxReport())
	for _, code := range []fault.Code{fault.LinuxLib, fault.LinuxDisplay} {
		c := checkFor(r, code)
		if c.Code != code || !c.OK || c.Detail == "" {
			t.Errorf("%s = %+v, want passing Linux check", code, c)
		}
	}
	if failed := r.Failed(); len(failed) != 0 {
		t.Errorf("full Linux report failed: %+v", failed)
	}
	lib := checkFor(r, fault.LinuxLib)
	for _, want := range []string{"backend xcb", "XCB", "Pango", "Cairo", "GObject", "fontconfig"} {
		if !strings.Contains(lib.Detail, want) {
			t.Errorf("E306 pass detail = %q, want %q", lib.Detail, want)
		}
	}
	if strings.Contains(lib.Detail, "GTK3") {
		t.Errorf("xcb success summary should not require GTK3: %q", lib.Detail)
	}
}

func TestLinuxChecksMissingRequiredLibraries(t *testing.T) {
	l := fullLinuxReport()
	missing := map[string]bool{"libxcb.so.1": true, "libpango-1.0.so.0": true, "libcairo.so.2": true}
	for i := range l.Libraries {
		if missing[l.Libraries[i].Soname] {
			l.Libraries[i].Present = false
			l.Libraries[i].Detail = "missing; install " + l.Libraries[i].Name
		}
	}
	r := reportWithLinux(l)
	r.Checks = checks(r)
	c := checkFor(r, fault.LinuxLib)
	if c.OK {
		t.Fatalf("E306 = %+v, want failure", c)
	}
	for _, want := range []string{"libxcb.so.1", "libpango-1.0.so.0", "libcairo.so.2", "install XCB", "install Pango", "install Cairo"} {
		if !strings.Contains(c.Detail, want) {
			t.Errorf("E306 detail = %q, want %q", c.Detail, want)
		}
	}
	explain := r.Explain()
	for _, want := range []string{"FAILED    E306", string(fault.LinuxLib), fault.Doc(), "libxcb.so.1"} {
		if !strings.Contains(explain, want) {
			t.Errorf("Explain() = %q, want %q", explain, want)
		}
	}
}

func TestLinuxChecksUnavailableBackend(t *testing.T) {
	l := fullLinuxReport()
	l.Backend = "unavailable"
	l.BackendDetail = "no usable display: Wayland needs GTK 3 (libgtk-3.so.0), and no X11/XWayland DISPLAY is set"
	for i := range l.Libraries {
		switch l.Libraries[i].Name {
		case "GTK3":
			l.Libraries[i].Present = false
			l.Libraries[i].Required = false
			l.Libraries[i].Detail = "missing; optional for native Wayland"
		case "XCB":
			l.Libraries[i].Required = false
			l.Libraries[i].Detail = "found (not required for unavailable/Wayland)"
		}
	}
	r := reportWithLinux(l)
	r.Checks = checks(r)
	c := checkFor(r, fault.LinuxDisplay)
	if c.OK || !strings.Contains(c.Detail, "GTK 3") || !strings.Contains(c.Detail, "XWayland") {
		t.Errorf("E307 = %+v, want unavailable backend detail", c)
	}
	if lib := checkFor(r, fault.LinuxLib); !lib.OK {
		t.Errorf("E306 = %+v, optional GTK 3 missing must not fail E306", lib)
	}
	if !strings.Contains(r.Explain(), "E307") {
		t.Errorf("Explain() missing E307: %s", r.Explain())
	}
}

func TestLinuxChecksGtkWaylandAttempt(t *testing.T) {
	l := fullLinuxReport()
	l.SessionType = "wayland"
	l.WaylandDisplay = true
	l.Backend = "gtk-wayland"
	l.BackendDetail = "GTK 3 native Wayland is attempted first; it does not load XCB"
	for i := range l.Libraries {
		switch l.Libraries[i].Name {
		case "GTK3":
			l.Libraries[i].Required = true
		case "XCB":
			l.Libraries[i].Present = false
			l.Libraries[i].Required = false
			l.Libraries[i].Detail = "missing; only needed for X11/XWayland (xcb or xcb-fallback); native GTK Wayland does not load libxcb"
		}
	}
	r := reportWithLinux(l)
	r.Checks = checks(r)
	c := checkFor(r, fault.LinuxDisplay)
	if !c.OK || !strings.Contains(c.Detail, "gtk-wayland") || !strings.Contains(c.Detail, "attempted") {
		t.Errorf("E307 = %+v, want passing Wayland attempt", c)
	}
	lib := checkFor(r, fault.LinuxLib)
	if !lib.OK || strings.Contains(lib.Detail, "libxcb") {
		t.Errorf("E306 = %+v, missing XCB must not fail native GTK Wayland", lib)
	}
	if len(r.Failed()) != 0 {
		t.Errorf("GTK Wayland with XCB missing failed: %+v", r.Failed())
	}
}

func TestLinuxChecksFallbackMissingXCB(t *testing.T) {
	l := fullLinuxReport()
	l.Backend = "xcb-fallback"
	l.BackendDetail = "GTK 3 is unavailable; an X11/XWayland display is set and Viva uses the XCB fallback"
	for i := range l.Libraries {
		switch l.Libraries[i].Name {
		case "GTK3":
			l.Libraries[i].Present = false
			l.Libraries[i].Required = false
			l.Libraries[i].Detail = "missing; optional for native Wayland"
		case "XCB":
			l.Libraries[i].Present = false
			l.Libraries[i].Required = true
			l.Libraries[i].Detail = "missing; install libxcb1 (Debian/Ubuntu: sudo apt install libxcb1)"
		}
	}
	r := reportWithLinux(l)
	r.Checks = checks(r)
	lib := checkFor(r, fault.LinuxLib)
	if lib.OK || !strings.Contains(lib.Detail, "xcb-fallback") || !strings.Contains(lib.Detail, "libxcb.so.1") {
		t.Errorf("E306 = %+v, want missing XCB on fallback backend", lib)
	}
	if disp := checkFor(r, fault.LinuxDisplay); !disp.OK {
		t.Errorf("E307 = %+v, fallback backend should pass display check", disp)
	}
}

func TestLinuxChecksOptionalVulkanMissingJSONAndText(t *testing.T) {
	l := fullLinuxReport()
	for i := range l.Libraries {
		if l.Libraries[i].Name == "Vulkan" {
			l.Libraries[i].Present = false
			l.Libraries[i].Detail = "missing; optional for GPU rendering: install libvulkan1"
		}
	}
	r := reportWithLinux(l)
	r.Checks = checks(r)
	if len(r.Failed()) != 0 {
		t.Fatalf("optional Vulkan missing failed checks: %+v", r.Failed())
	}
	text, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var decoded Report
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Linux == nil || decoded.Linux.Backend != "xcb" {
		t.Fatalf("JSON linux = %+v", decoded.Linux)
	}
	found := false
	for _, lib := range decoded.Linux.Libraries {
		if lib.Name == "Vulkan" {
			found = true
			if lib.Present || lib.Required || !strings.Contains(lib.Detail, "optional") {
				t.Errorf("JSON Vulkan = %+v, want optional missing", lib)
			}
		}
	}
	if !found {
		t.Fatal("JSON report lost Vulkan library")
	}
	var out strings.Builder
	r.Text(&out)
	got := out.String()
	for _, want := range []string{"linux:    backend xcb", "library:  Vulkan", "optional for GPU rendering", "renderer:", "transparency:", "cannot observe", "application log"} {
		if !strings.Contains(got, want) {
			t.Errorf("Text() = %q, want %q", got, want)
		}
	}
	if strings.Contains(got, "FAILED") {
		t.Errorf("Text() claimed a failure for optional Vulkan: %q", got)
	}
}

func TestLinuxChecksAbsentOffLinux(t *testing.T) {
	r := Report{
		Platform: "windows/amd64",
		Settings: SettingsReport{Path: "p"},
		Native:   NativeReport{Found: true},
		Profiles: []ProfileReport{{ID: "pwsh", Available: true}},
	}
	for _, code := range []fault.Code{fault.LinuxLib, fault.LinuxDisplay} {
		if c := checkFor(r, code); c.Code != "" {
			t.Errorf("non-Linux report produced Linux check %+v", c)
		}
	}
	var out strings.Builder
	r.Text(&out)
	if strings.Contains(out.String(), "linux:") || strings.Contains(out.String(), "library:") {
		t.Errorf("non-Linux Text printed Linux lines: %q", out.String())
	}
}

func TestCollectLinuxEnvironment(t *testing.T) {
	r := Collect()
	hasLib, hasDisplay := false, false
	for _, c := range r.Checks {
		switch c.Code {
		case fault.LinuxLib:
			hasLib = true
		case fault.LinuxDisplay:
			hasDisplay = true
		}
	}
	if runtime.GOOS == "linux" {
		if r.Linux == nil {
			t.Fatal("Collect() did not include Linux environment on Linux")
		}
		if !hasLib || !hasDisplay {
			t.Errorf("Collect() missing Linux checks: lib=%v display=%v", hasLib, hasDisplay)
		}
		if r.Linux.Backend == "" || r.Linux.RendererHint == "" || r.Linux.TransparencyNote == "" {
			t.Errorf("incomplete Linux report: %+v", r.Linux)
		}
	} else {
		if r.Linux != nil || hasLib || hasDisplay {
			t.Errorf("non-Linux Collect() reported Linux: %+v lib=%v display=%v", r.Linux, hasLib, hasDisplay)
		}
	}
}

func TestDiagDoesNotInstallVivaDiagnosticsOrOpenWindow(t *testing.T) {
	seen := 0
	diagnostics.SetHandler(func(diagnostics.Event) { seen++ })
	defer diagnostics.SetHandler(nil)
	out, _, handled, code := run(t, "diag", "--json")
	if !handled || code != 0 {
		t.Fatalf("Run(diag) = %v, %d", handled, code)
	}
	diagnostics.Report(diagnostics.Info, "window", "probe", "handler still ours")
	if seen != 1 {
		t.Fatalf("diagnostics sentinel saw %d events, want 1 (cli must not replace or start the window)", seen)
	}
	if strings.Contains(out, "vivaterm: viva") {
		t.Error("diag output included window diagnostics")
	}
}

func TestRedactLinuxFields(t *testing.T) {
	l := fullLinuxReport()
	l.BackendDetail = "using /home/me/.config path"
	l.Libraries[0].Detail = "missing under /home/me/.config"
	r := reportWithLinux(l)
	got := r.Redact([][2]string{{"/home/me", "%HOME%"}})
	if got.Linux == nil || strings.Contains(got.Linux.BackendDetail, "/home/me") || strings.Contains(got.Linux.Libraries[0].Detail, "/home/me") {
		t.Errorf("Redact Linux = %+v, want paths replaced", got.Linux)
	}
	if !strings.Contains(r.Linux.BackendDetail, "/home/me") {
		t.Error("Redact mutated the input report's Linux data")
	}
}
