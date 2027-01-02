//go:build !linux

package sys

// LinuxDiagnostics has no answer off Linux: the diagnostic does not report
// Linux library or display checks there.
func LinuxDiagnostics() (LinuxReport, bool) { return LinuxReport{}, false }
