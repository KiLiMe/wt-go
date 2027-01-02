package cli

import (
	"strings"

	"vivaterm/internal/fault"
)

// linuxChecks are the Linux-only checks: libraries required by the selected
// display backend and whether that backend can actually open a window.
// Optional GTK 3/Vulkan absence is reported by LinuxReport, not as a failed
// check.
func linuxChecks(r Report) []Check {
	l := r.Linux
	if l == nil {
		return nil
	}
	var out [2]Check
	var missing, required []string
	for _, lib := range l.Libraries {
		if !lib.Required {
			continue
		}
		required = append(required, lib.Name)
		if !lib.Present {
			missing = append(missing, lib.Soname+": "+lib.Detail)
		}
	}
	if len(missing) > 0 {
		out[0] = Check{Code: fault.LinuxLib, OK: false, Detail: "missing Linux libraries required for backend " + or(l.Backend, "unavailable") + ": " + strings.Join(missing, "; ")}
	} else {
		summary := "required libraries found for backend " + or(l.Backend, "unavailable")
		if len(required) > 0 {
			summary += " (" + strings.Join(required, ", ") + ")"
		}
		out[0] = Check{Code: fault.LinuxLib, OK: true, Detail: summary}
	}
	backend := l.Backend
	if backend == "" {
		backend = "unavailable"
	}
	if backend == "unavailable" {
		out[1] = Check{Code: fault.LinuxDisplay, OK: false, Detail: or(l.BackendDetail, "no usable Linux display backend")}
	} else {
		out[1] = Check{Code: fault.LinuxDisplay, OK: true, Detail: backend + ": " + l.BackendDetail}
	}
	return out[:]
}
