package termview

import "testing"

// TestAltSendsEscapePlatformDefaults pins the legacy OptionAsAlt default:
// macOS keeps Option for text composition/accented characters (false), while
// Linux and Windows keep their existing Alt/Meta routing (true).
func TestAltSendsEscapePlatformDefaults(t *testing.T) {
	for _, tc := range []struct {
		goos string
		want bool
	}{
		{"darwin", false},
		{"linux", true},
		{"windows", true},
		{"", true},
	} {
		if got := altSendsEscape(tc.goos); got != tc.want {
			t.Errorf("altSendsEscape(%q) = %v, want %v", tc.goos, got, tc.want)
		}
	}
}

// TestKeyReleasesPlatformAndKittyFlags pins the dynamic release policy:
// Linux/Windows always request releases; macOS asks for them whenever any Kitty
// keyboard flag is set (disambiguate 1, event types 2, alternate keys 4,
// report all keys 8, combinations such as 9, associated text 16), because Viva
// v0.7.2 prioritizes KeyReleases over AltSendsEscape and non-zero flags must
// reach Ghostty's key encoder instead of bypassing it as TextInsert.
func TestKeyReleasesPlatformAndKittyFlags(t *testing.T) {
	for _, tc := range []struct {
		goos  string
		flags int
		want  bool
	}{
		{"darwin", 0, false},
		{"darwin", 1, true},
		{"darwin", 2, true},
		{"darwin", 4, true},
		{"darwin", 8, true},
		{"darwin", 9, true},
		{"darwin", 16, true},
		{"darwin", 11, true},
		{"linux", 0, true},
		{"linux", 9, true},
		{"windows", 0, true},
		{"windows", 9, true},
	} {
		if got := keyReleases(tc.goos, tc.flags); got != tc.want {
			t.Errorf("keyReleases(%q, %d) = %v, want %v", tc.goos, tc.flags, got, tc.want)
		}
	}
}
