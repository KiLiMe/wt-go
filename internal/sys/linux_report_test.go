package sys

import (
	"strings"
	"testing"
)

func allLinuxLibs(present map[string]bool) func(string) bool {
	return func(soname string) bool {
		if present == nil {
			return true
		}
		if v, ok := present[soname]; ok {
			return v
		}
		return true
	}
}

func findLinuxLibrary(r LinuxReport, name string) LinuxLibrary {
	for _, lib := range r.Libraries {
		if lib.Name == name {
			return lib
		}
	}
	return LinuxLibrary{}
}

func requiredLinuxMissing(r LinuxReport) []string {
	var out []string
	for _, lib := range r.Libraries {
		if lib.Required && !lib.Present {
			out = append(out, lib.Soname)
		}
	}
	return out
}

func TestLinuxReportFullEnvironment(t *testing.T) {
	r := linuxReportFor(LinuxEnv{SessionType: "x11", Display: ":0"}, allLinuxLibs(nil))
	if r.Backend != "xcb" {
		t.Fatalf("backend = %q, want xcb", r.Backend)
	}
	if !r.X11Display || r.WaylandDisplay || r.WaylandSocket {
		t.Errorf("display flags = %+v", r)
	}
	for _, name := range []string{"XCB", "Pango", "PangoCairo", "Cairo", "GObject", "fontconfig"} {
		lib := findLinuxLibrary(r, name)
		if !lib.Present || !lib.Required {
			t.Errorf("required library %s = %+v, want present and required", name, lib)
		}
		if name == "fontconfig" {
			if !strings.Contains(lib.Detail, "font discovery") || !strings.Contains(lib.Detail, "not tested") {
				t.Errorf("fontconfig detail = %q, want role and untested CJK note", lib.Detail)
			}
		} else if lib.Detail != "found" {
			t.Errorf("required library %s detail = %q, want found", name, lib.Detail)
		}
	}
	if gtk := findLinuxLibrary(r, "GTK3"); gtk.Required || !gtk.Present {
		t.Errorf("GTK3 on xcb = %+v, want present and not required", gtk)
	}
	if vulkan := findLinuxLibrary(r, "Vulkan"); vulkan.Required || !vulkan.Present {
		t.Errorf("Vulkan = %+v, want optional", vulkan)
	}
	if !strings.Contains(r.CJKFontNote, "not tested") || !strings.Contains(r.CJKFontNote, "fc-list :lang=zh") {
		t.Errorf("CJK note = %q, want untested coverage plus hint", r.CJKFontNote)
	}
	if !strings.Contains(r.RendererHint, "cannot confirm") || !strings.Contains(r.RendererHint, "hardware Vulkan success has no Info event") {
		t.Errorf("renderer hint = %q, want honest runtime limitation", r.RendererHint)
	}
	if strings.Contains(r.RendererHint, "chosen for a window is logged") {
		t.Errorf("renderer hint still promises runtime confirmation: %q", r.RendererHint)
	}
	if !strings.Contains(r.TransparencyNote, "cannot observe") || !strings.Contains(r.TransparencyNote, "application log") || !strings.Contains(r.TransparencyNote, "not a Viva diagnostic") {
		t.Errorf("transparency note = %q, want app-log limitation", r.TransparencyNote)
	}
}

func TestLinuxReportWaylandGtkDoesNotRequireXCB(t *testing.T) {
	r := linuxReportFor(LinuxEnv{SessionType: "wayland", WaylandDisplay: "wayland-0"},
		allLinuxLibs(map[string]bool{"libxcb.so.1": false}))
	if r.Backend != "gtk-wayland" {
		t.Fatalf("backend = %q, want gtk-wayland", r.Backend)
	}
	xcb := findLinuxLibrary(r, "XCB")
	if xcb.Present || xcb.Required || !strings.Contains(xcb.Detail, "not required") && !strings.Contains(xcb.Detail, "only needed") {
		t.Errorf("XCB on native Wayland = %+v, want optional missing", xcb)
	}
	gtk := findLinuxLibrary(r, "GTK3")
	if !gtk.Present || !gtk.Required {
		t.Errorf("GTK3 on gtk-wayland = %+v, want required present", gtk)
	}
	if missing := requiredLinuxMissing(r); len(missing) != 0 {
		t.Errorf("missing required libraries on GTK Wayland = %v, want none", missing)
	}
}

func TestLinuxReportX11AndFallbackRequireXCB(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  LinuxEnv
		want string
		gtk  bool
	}{
		{"x11", LinuxEnv{SessionType: "x11", Display: ":0"}, "xcb", true},
		{"fallback", LinuxEnv{SessionType: "wayland", WaylandDisplay: "wayland-0", Display: ":0"}, "xcb-fallback", false},
	} {
		present := map[string]bool{"libxcb.so.1": false, "libgtk-3.so.0": tc.gtk}
		r := linuxReportFor(tc.env, allLinuxLibs(present))
		if r.Backend != tc.want {
			t.Fatalf("%s backend = %q, want %q", tc.name, r.Backend, tc.want)
		}
		xcb := findLinuxLibrary(r, "XCB")
		if !xcb.Required || xcb.Present || !strings.Contains(xcb.Detail, "missing") {
			t.Errorf("%s XCB = %+v, want required missing", tc.name, xcb)
		}
		if missing := requiredLinuxMissing(r); len(missing) != 1 || missing[0] != "libxcb.so.1" {
			t.Errorf("%s missing required = %v, want just libxcb", tc.name, missing)
		}
	}
}

func TestLinuxReportWaylandWithoutGtk3(t *testing.T) {
	wayland := LinuxEnv{SessionType: "wayland", WaylandDisplay: "wayland-0", Display: ":0"}
	fallback := linuxReportFor(wayland, allLinuxLibs(map[string]bool{"libgtk-3.so.0": false}))
	if fallback.Backend != "xcb-fallback" || !strings.Contains(fallback.BackendDetail, "XCB fallback") {
		t.Errorf("missing GTK3 with X11 = %q %q, want xcb-fallback", fallback.Backend, fallback.BackendDetail)
	}
	if gtk := findLinuxLibrary(fallback, "GTK3"); gtk.Required || gtk.Present || !strings.Contains(gtk.Detail, "optional") {
		t.Errorf("GTK3 fallback = %+v, want optional missing", gtk)
	}

	none := wayland
	none.Display = ""
	unavailable := linuxReportFor(none, allLinuxLibs(map[string]bool{"libgtk-3.so.0": false}))
	if unavailable.Backend != "unavailable" {
		t.Errorf("missing GTK3 without XWayland backend = %q, want unavailable", unavailable.Backend)
	}
	for _, want := range []string{"GTK 3", "libgtk-3", "XWayland", "DISPLAY"} {
		if !strings.Contains(unavailable.BackendDetail, want) {
			t.Errorf("unavailable detail = %q, want %q", unavailable.BackendDetail, want)
		}
	}
	if xcb := findLinuxLibrary(unavailable, "XCB"); xcb.Required {
		t.Errorf("unavailable backend marked XCB required: %+v", xcb)
	}
	if gtk := findLinuxLibrary(unavailable, "GTK3"); gtk.Required {
		t.Errorf("unavailable backend marked GTK3 required: %+v", gtk)
	}
}

func TestLinuxReportMissingTextStack(t *testing.T) {
	missing := map[string]bool{
		"libpango-1.0.so.0":      false,
		"libpangocairo-1.0.so.0": false,
		"libcairo.so.2":          false,
		"libgobject-2.0.so.0":    false,
		"libfontconfig.so.1":     false,
	}
	r := linuxReportFor(LinuxEnv{SessionType: "x11", Display: ":0"}, allLinuxLibs(missing))
	for _, name := range []string{"Pango", "PangoCairo", "Cairo", "GObject", "fontconfig"} {
		lib := findLinuxLibrary(r, name)
		if lib.Present || !lib.Required {
			t.Errorf("%s = %+v, want required missing", name, lib)
		}
		if !strings.Contains(lib.Detail, "missing") || !strings.Contains(lib.Detail, "install") {
			t.Errorf("%s detail = %q, want missing install action", name, lib.Detail)
		}
	}
	if got := requiredLinuxMissing(r); len(got) != len(missing) {
		t.Errorf("missing required = %v, want %d entries", got, len(missing))
	}
	if !strings.Contains(r.CJKFontNote, "not tested") || !strings.Contains(r.CJKFontNote, "fontconfig is missing") {
		t.Errorf("CJK note = %q, want fontconfig missing hint", r.CJKFontNote)
	}
}

func TestLinuxReportWaylandSocketAndGdkBackendOrder(t *testing.T) {
	socket := linuxReportFor(LinuxEnv{WaylandSocket: "0"}, allLinuxLibs(nil))
	if !socket.WaylandSocket || socket.Backend != "gtk-wayland" {
		t.Errorf("WAYLAND_SOCKET backend = %q flags=%+v, want gtk-wayland", socket.Backend, socket)
	}
	x11First := linuxReportFor(LinuxEnv{GDKBackend: "x11,wayland", Display: ":0"}, allLinuxLibs(nil))
	if x11First.Backend != "xcb" {
		t.Errorf("GDK_BACKEND=x11,wayland backend = %q, want xcb", x11First.Backend)
	}
	waylandFirst := linuxReportFor(LinuxEnv{GDKBackend: "wayland,x11", Display: ":0"}, allLinuxLibs(nil))
	if waylandFirst.Backend != "gtk-wayland" {
		t.Errorf("GDK_BACKEND=wayland,x11 backend = %q, want gtk-wayland", waylandFirst.Backend)
	}
	starWayland := linuxReportFor(LinuxEnv{GDKBackend: "*", WaylandDisplay: "wayland-0"}, allLinuxLibs(nil))
	if starWayland.Backend != "gtk-wayland" {
		t.Errorf("GDK_BACKEND=* Wayland backend = %q, want gtk-wayland", starWayland.Backend)
	}
	starX11 := linuxReportFor(LinuxEnv{GDKBackend: "*", SessionType: "x11", Display: ":0"}, allLinuxLibs(nil))
	if starX11.Backend != "xcb" {
		t.Errorf("GDK_BACKEND=* x11 backend = %q, want xcb", starX11.Backend)
	}
}

func TestLinuxReportX11WithoutDisplayAndForcedX11(t *testing.T) {
	// Viva's tryWayland treats DISPLAY=="" as a Wayland hint even in an X11
	// session; without GTK3 and without X11 this is unavailable.
	noGtk := linuxReportFor(LinuxEnv{SessionType: "x11"}, allLinuxLibs(map[string]bool{"libgtk-3.so.0": false}))
	if noGtk.Backend != "unavailable" {
		t.Errorf("x11 without DISPLAY/GTK3 backend = %q, want unavailable", noGtk.Backend)
	}
	if !strings.Contains(noGtk.BackendDetail, "GTK 3") || !strings.Contains(noGtk.BackendDetail, "DISPLAY") {
		t.Errorf("x11 without display detail = %q", noGtk.BackendDetail)
	}
	// With GTK3 the same environment is a Wayland attempt (Viva checks DISPLAY
	// emptiness before XDG_SESSION_TYPE=x11).
	withGtk := linuxReportFor(LinuxEnv{SessionType: "x11"}, allLinuxLibs(nil))
	if withGtk.Backend != "gtk-wayland" {
		t.Errorf("x11 without DISPLAY with GTK3 backend = %q, want gtk-wayland attempt", withGtk.Backend)
	}
	forced := linuxReportFor(LinuxEnv{GDKBackend: "x11"}, allLinuxLibs(nil))
	if forced.Backend != "unavailable" {
		t.Errorf("forced x11 without DISPLAY backend = %q, want unavailable", forced.Backend)
	}
	if !strings.Contains(forced.BackendDetail, "DISPLAY") {
		t.Errorf("forced x11 detail = %q, want DISPLAY action", forced.BackendDetail)
	}
}

func TestLinuxReportOptionalVulkanMissing(t *testing.T) {
	r := linuxReportFor(LinuxEnv{SessionType: "x11", Display: ":0"}, allLinuxLibs(map[string]bool{
		"libvulkan.so.1": false,
	}))
	vulkan := findLinuxLibrary(r, "Vulkan")
	if vulkan.Present {
		t.Fatal("Vulkan reported present")
	}
	if vulkan.Required {
		t.Error("Vulkan must be optional")
	}
	if !strings.Contains(vulkan.Detail, "optional") || !strings.Contains(vulkan.Detail, "libvulkan1") {
		t.Errorf("Vulkan detail = %q, want optional install hint", vulkan.Detail)
	}
	if r.Backend != "xcb" || len(requiredLinuxMissing(r)) != 0 {
		t.Errorf("missing optional Vulkan changed required state: backend=%q missing=%v", r.Backend, requiredLinuxMissing(r))
	}
}

func TestLinuxRendererHintEnvironment(t *testing.T) {
	cases := []struct {
		name string
		env  LinuxEnv
		want []string
	}{
		{"software forced ignores renderer", LinuxEnv{SoftwareRender: "1", LinuxRenderer: "vulkan"}, []string{"VIVA_SOFTWARE_RENDERING=1", "CPU rasterizer", "VIVA_LINUX_RENDERER is not used", "cannot confirm"}},
		{"software non-1 plus vulkan", LinuxEnv{SoftwareRender: "0", LinuxRenderer: "vulkan"}, []string{"non-1 value", "ignored", "VIVA_LINUX_RENDERER=vulkan", "software Vulkan", "cannot confirm"}},
		{"software non-1 plus unknown", LinuxEnv{SoftwareRender: "0", LinuxRenderer: "opengl"}, []string{"non-1 value", "ignored", "unknown value", "render/renderer-env", "cannot confirm"}},
		{"software non-1 alone", LinuxEnv{SoftwareRender: "0"}, []string{"non-1 value", "does not force", "cannot confirm"}},
		{"vulkan requested", LinuxEnv{LinuxRenderer: "vulkan"}, []string{"VIVA_LINUX_RENDERER=vulkan", "keeps Vulkan enabled", "software Vulkan", "cannot confirm"}},
		{"unknown renderer", LinuxEnv{LinuxRenderer: "opengl"}, []string{"unknown value", "only vulkan is supported", "render/renderer-env", "cannot confirm"}},
		{"auto", LinuxEnv{}, []string{"auto:", "CPU fallback", "cannot confirm", "hardware Vulkan success has no Info event"}},
	}
	for _, tc := range cases {
		got := linuxReportFor(tc.env, allLinuxLibs(nil)).RendererHint
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s renderer hint = %q, want %q", tc.name, got, want)
			}
		}
		if strings.Contains(got, "chosen for a window is logged") {
			t.Errorf("%s still promises runtime confirmation: %q", tc.name, got)
		}
	}
}
