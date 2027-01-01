package desktop

import (
	"os"

	"vivaterm/internal/store"
)

// softwareRenderingEnv is Viva's switch for forcing its CPU/software renderer
// on Linux, Windows and macOS. It is read when Viva creates the window.
const softwareRenderingEnv = "VIVA_SOFTWARE_RENDERING"

// gpuAccelerationEnv decides whether the setting needs to set Viva's
// software-rendering environment variable. "auto" leaves Viva alone; "off"
// sets it to 1 unless the environment already names a value, which is the
// override a person wrote down for this run.
func gpuAccelerationEnv(s store.Settings, current string) (string, bool) {
	if s.GPUAcceleration != "off" || current != "" {
		return "", false
	}
	return "1", true
}

// applyGPUAcceleration hands the setting to Viva before the window is created.
// Viva reads VIVA_SOFTWARE_RENDERING during window creation, so a change in
// the settings takes effect on the next start.
func applyGPUAcceleration(s store.Settings) {
	if value, ok := gpuAccelerationEnv(s, os.Getenv(softwareRenderingEnv)); ok {
		_ = os.Setenv(softwareRenderingEnv, value)
	}
}
