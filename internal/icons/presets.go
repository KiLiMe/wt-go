package icons

import "github.com/vivaui/viva/gfx"

// presetIcons maps the profile preset keys to the compiled multi-color shell
// marks. The SVG sources live in presets/ and preserve main's shapes and
// palettes; the profile package owns the keys and the settings page offers
// them in this order.
var presetIcons = map[string]gfx.Icon{
	"pwsh7:official":     PresetPwsh7Official,
	"pwsh7:violet":       PresetPwsh7Violet,
	"pwsh7:light":        PresetPwsh7Light,
	"powershell:classic": PresetPowershellClassic,
	"powershell:ocean":   PresetPowershellOcean,
	"powershell:amber":   PresetPowershellAmber,
	"cmd:black":          PresetCmdBlack,
	"cmd:matrix":         PresetCmdMatrix,
	"cmd:amber":          PresetCmdAmber,
	"bash:gnu":           PresetBashGnu,
	"bash:ubuntu":        PresetBashUbuntu,
	"bash:arch":          PresetBashArch,
}

// Preset returns the multi-color mark a profile preset key names.
func Preset(key string) (gfx.Icon, bool) {
	icon, ok := presetIcons[key]
	return icon, ok
}
