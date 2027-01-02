//go:build linux

package sys

import (
	"os"

	"github.com/ebitengine/purego"
)

// LinuxDiagnostics probes the Linux display environment and the shared
// libraries Viva loads without creating a window. Libraries are opened through
// the dynamic loader so the answer is what this process would load, not a
// parse of a distro-dependent cache.
func LinuxDiagnostics() (LinuxReport, bool) {
	env := LinuxEnv{
		SessionType:    os.Getenv("XDG_SESSION_TYPE"),
		Display:        os.Getenv("DISPLAY"),
		WaylandDisplay: os.Getenv("WAYLAND_DISPLAY"),
		WaylandSocket:  os.Getenv("WAYLAND_SOCKET"),
		GDKBackend:     os.Getenv("GDK_BACKEND"),
		SoftwareRender: os.Getenv("VIVA_SOFTWARE_RENDERING"),
		LinuxRenderer:  os.Getenv("VIVA_LINUX_RENDERER"),
	}
	return linuxReportFor(env, probeLinuxLibrary), true
}

// probeLinuxLibrary opens and closes soname the same way Viva does at runtime;
// a missing library or a failed dependency is reported as absent, never a
// panic.
func probeLinuxLibrary(soname string) (present bool) {
	defer func() {
		if recover() != nil {
			present = false
		}
	}()
	handle, err := purego.Dlopen(soname, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if handle != 0 {
		_ = purego.Dlclose(handle)
	}
	return err == nil && handle != 0
}
