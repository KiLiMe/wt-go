package sys

import "strings"

// LinuxLibrary is one shared library Viva loads on Linux: whether this
// machine has it now, whether the selected backend requires it, and what to
// install when it is absent.
type LinuxLibrary struct {
	Name     string `json:"name"`
	Soname   string `json:"soname"`
	Required bool   `json:"required"`
	Present  bool   `json:"present"`
	Detail   string `json:"detail"`
}

// LinuxReport is what a diagnostic can tell about Linux without creating a
// window: the display backend Viva will try, the libraries that backend loads
// and the environment's renderer choice. The compositor, renderer and
// transparency state of a running window are runtime facts this process
// cannot observe.
type LinuxReport struct {
	SessionType      string         `json:"session_type,omitempty"`
	WaylandDisplay   bool           `json:"wayland_display,omitempty"`
	WaylandSocket    bool           `json:"wayland_socket,omitempty"`
	X11Display       bool           `json:"x11_display"`
	GDKBackend       string         `json:"gdk_backend,omitempty"`
	Backend          string         `json:"backend"`
	BackendDetail    string         `json:"backend_detail"`
	Libraries        []LinuxLibrary `json:"libraries"`
	CJKFontNote      string         `json:"cjk_font_note"`
	RendererHint     string         `json:"renderer_hint"`
	TransparencyNote string         `json:"transparency_note"`
}

// LinuxEnv is the Linux display and renderer environment a diagnostic reads.
type LinuxEnv struct {
	SessionType    string
	Display        string
	WaylandDisplay string
	WaylandSocket  string
	GDKBackend     string
	SoftwareRender string
	LinuxRenderer  string
}

type linuxLibrarySpec struct {
	name, soname, fix string
	// required is true for the text stack every Linux window needs; XCB and
	// GTK3 are marked required per selected backend below.
	required bool
}

var linuxLibrarySpecs = []linuxLibrarySpec{
	{"XCB", "libxcb.so.1", "install libxcb1 (Debian/Ubuntu: sudo apt install libxcb1)", false},
	{"Pango", "libpango-1.0.so.0", "install Pango (Debian/Ubuntu: sudo apt install libpango-1.0-0)", true},
	{"PangoCairo", "libpangocairo-1.0.so.0", "install PangoCairo (Debian/Ubuntu: sudo apt install libpangocairo-1.0-0)", true},
	{"Cairo", "libcairo.so.2", "install Cairo (Debian/Ubuntu: sudo apt install libcairo2)", true},
	{"GObject", "libgobject-2.0.so.0", "install GLib/GObject (Debian/Ubuntu: sudo apt install libglib2.0-0)", true},
	{"fontconfig", "libfontconfig.so.1", "install fontconfig and a CJK font (Debian/Ubuntu: sudo apt install fontconfig fonts-noto-cjk)", true},
	{"GTK3", "libgtk-3.so.0", "optional for native Wayland: install GTK 3 (Debian/Ubuntu: libgtk-3-0t64 or libgtk-3-0; its GLib/GObject/GDK/Pango/Cairo dependencies are resolved by the dynamic loader)", false},
	{"Vulkan", "libvulkan.so.1", "optional for GPU rendering: install libvulkan1 and a Vulkan driver (Debian/Ubuntu: sudo apt install libvulkan1 mesa-vulkan-drivers)", false},
}

func linuxHasWaylandDisplay(env LinuxEnv) bool {
	return strings.EqualFold(strings.TrimSpace(env.SessionType), "wayland") ||
		env.WaylandDisplay != "" || env.WaylandSocket != "" || env.Display == ""
}

// linuxTryWayland mirrors Viva's backend choice: an explicit X11 session or
// GDK_BACKEND=x11 selects XCB, while Wayland comes first when a Wayland display
// is indicated or no X11 display is set.
func linuxTryWayland(env LinuxEnv) bool {
	if strings.EqualFold(strings.TrimSpace(env.SessionType), "x11") && env.Display != "" {
		return false
	}
	for backend := range strings.SplitSeq(env.GDKBackend, ",") {
		switch strings.TrimSpace(backend) {
		case "x11":
			return false
		case "wayland":
			return true
		case "*":
			return linuxHasWaylandDisplay(env)
		}
	}
	return linuxHasWaylandDisplay(env)
}

// resolveLinuxBackend reports the static backend Viva will attempt and what
// happens when its first choice is unavailable. Whether GTK can actually reach
// the Wayland socket is only known at window creation.
func resolveLinuxBackend(env LinuxEnv, gtk3 bool) (backend, detail string) {
	tryWayland := linuxTryWayland(env)
	hasX11 := strings.TrimSpace(env.Display) != ""
	switch {
	case tryWayland && gtk3:
		return "gtk-wayland", "GTK 3 native Wayland is attempted first; it does not load XCB, and if GTK cannot open Wayland Viva falls back to XCB only when DISPLAY is set"
	case tryWayland && !gtk3:
		if hasX11 {
			return "xcb-fallback", "GTK 3 is unavailable, so native Wayland cannot be tried; an X11/XWayland display is set and Viva uses the XCB fallback"
		}
		return "unavailable", "no usable display: Wayland needs GTK 3 (libgtk-3.so.0), and no X11/XWayland DISPLAY is set for the XCB fallback; install GTK 3, enable XWayland/DISPLAY, or set GDK_BACKEND=x11 with an X11 display"
	case hasX11:
		return "xcb", "the X11/XWayland session selects the XCB backend"
	default:
		return "unavailable", "no usable display: DISPLAY is empty for the XCB backend; set DISPLAY (X11/XWayland) or use a Wayland session with GTK 3"
	}
}

func linuxRendererHint(env LinuxEnv) string {
	const limit = "diag cannot confirm the renderer a running window actually selected; Viva only reports fallbacks and environment warnings (hardware Vulkan success has no Info event)"
	sw, lr := env.SoftwareRender, env.LinuxRenderer
	switch {
	case sw == "1":
		return "VIVA_SOFTWARE_RENDERING=1 requests the CPU rasterizer on Linux (VIVA_LINUX_RENDERER is not used on this path); " + limit
	case sw != "" && lr == "vulkan":
		return "VIVA_SOFTWARE_RENDERING is set to a non-1 value (only 1 forces software), so it is ignored; VIVA_LINUX_RENDERER=vulkan keeps Vulkan enabled, including a software Vulkan device instead of CPU fallback; " + limit
	case sw != "" && lr != "":
		return "VIVA_SOFTWARE_RENDERING is set to a non-1 value (only 1 forces software), so it is ignored; VIVA_LINUX_RENDERER has an unknown value (only vulkan is supported) and Viva may report render/renderer-env; " + limit
	case sw != "":
		return "VIVA_SOFTWARE_RENDERING is set to a non-1 value (only 1 forces software), so it does not force the CPU rasterizer; " + limit
	case lr == "vulkan":
		return "VIVA_LINUX_RENDERER=vulkan keeps Vulkan enabled, including a software Vulkan device instead of CPU fallback; " + limit
	case lr != "":
		return "VIVA_LINUX_RENDERER has an unknown value (only vulkan is supported) and Viva may report render/renderer-env; " + limit
	default:
		return "auto: hardware Vulkan when usable, otherwise CPU fallback; " + limit
	}
}

func linuxLibraryRequired(name, backend string) bool {
	switch name {
	case "XCB":
		return backend == "xcb" || backend == "xcb-fallback"
	case "GTK3":
		return backend == "gtk-wayland"
	case "Vulkan":
		return false
	}
	for _, spec := range linuxLibrarySpecs {
		if spec.name == name {
			return spec.required
		}
	}
	return false
}

func linuxLibraryDetail(spec linuxLibrarySpec, present, required bool, backend string) string {
	if present {
		if spec.name == "fontconfig" {
			return "found (font discovery for the Pango/Cairo text stack; CJK font coverage is not tested)"
		}
		if spec.name == "XCB" && backend == "gtk-wayland" {
			return "found (not required for native GTK Wayland)"
		}
		if spec.name == "GTK3" && !required {
			return "found (optional; X11/XWayland uses XCB)"
		}
		return "found"
	}
	if required {
		return "missing; " + spec.fix
	}
	switch spec.name {
	case "XCB":
		return "missing; only needed for X11/XWayland (xcb or xcb-fallback); native GTK Wayland does not load libxcb"
	case "GTK3":
		return "missing; optional for native Wayland; X11/XWayland uses XCB separately"
	case "Vulkan":
		return "missing; optional for GPU rendering (Viva falls back to the CPU rasterizer); " + spec.fix
	default:
		return "missing; " + spec.fix
	}
}

// linuxReportFor builds the static Linux report from an environment and a
// library probe. load reports whether a soname can be opened; tests inject it.
func linuxReportFor(env LinuxEnv, load func(string) bool) LinuxReport {
	report := LinuxReport{
		SessionType:    env.SessionType,
		WaylandDisplay: env.WaylandDisplay != "",
		WaylandSocket:  env.WaylandSocket != "",
		X11Display:     strings.TrimSpace(env.Display) != "",
		GDKBackend:     env.GDKBackend,
		RendererHint:   linuxRendererHint(env),
		TransparencyNote: "diag cannot observe the running compositor or whether a window's transparency is active; " +
			"this application logs 'vivaterm: transparency active/inactive' transitions to vivaterm.log when Viva reports them " +
			"(an application log, not a Viva diagnostic), while About/settings only show an inactive fallback notice",
	}
	available := make(map[string]bool, len(linuxLibrarySpecs))
	for _, spec := range linuxLibrarySpecs {
		ok := false
		if load != nil {
			ok = load(spec.soname)
		}
		available[spec.name] = ok
	}
	report.Backend, report.BackendDetail = resolveLinuxBackend(env, available["GTK3"])
	for _, spec := range linuxLibrarySpecs {
		required := linuxLibraryRequired(spec.name, report.Backend)
		report.Libraries = append(report.Libraries, LinuxLibrary{
			Name: spec.name, Soname: spec.soname, Required: required,
			Present: available[spec.name], Detail: linuxLibraryDetail(spec, available[spec.name], required, report.Backend),
		})
	}
	if available["fontconfig"] {
		report.CJKFontNote = "CJK font coverage was not tested; fontconfig is present, verify installed CJK fonts with: fc-list :lang=zh"
	} else {
		report.CJKFontNote = "CJK font coverage was not tested; fontconfig is missing, install fontconfig and a CJK font, then check fc-list :lang=zh"
	}
	return report
}
