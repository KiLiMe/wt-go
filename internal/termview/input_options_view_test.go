//go:build linux || darwin

package termview

import (
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
)

// TestViewTextOptionAndKeyReleasesFields checks the actual fields View.Text
// hands to Viva for the platform and protocol state. On macOS the default
// program gets Option composition (AltSendsEscape=false, KeyReleases=false),
// while a program that enables any Kitty keyboard flag switches to
// KeyReleases=true so printable keys reach the encoder (where Viva's
// KeyReleases-over-AltSendsEscape priority still applies).
func TestViewTextOptionAndKeyReleasesFields(t *testing.T) {
	t.Run("default protocol", func(t *testing.T) {
		s := startView(t, "printf 'READY\\r\\n'; cat")
		waitView(t, s, "default keyboard flags", func() bool {
			return strings.Contains(s.Contents(), "READY")
		})
		if flags := s.KittyKeyboardFlags(); flags != 0 {
			t.Fatalf("default KittyKeyboardFlags = %d, want 0", flags)
		}
		input := (&View{Session: s}).Text(app.TextInputContext{Terminal: true})
		if input == nil {
			t.Fatal("View.Text returned nil for a live terminal")
		}
		if input.AltSendsEscape != altSendsEscape(runtime.GOOS) {
			t.Errorf("AltSendsEscape = %v, want %v", input.AltSendsEscape, altSendsEscape(runtime.GOOS))
		}
		if input.KeyReleases != keyReleases(runtime.GOOS, 0) {
			t.Errorf("KeyReleases = %v, want %v", input.KeyReleases, keyReleases(runtime.GOOS, 0))
		}
		if runtime.GOOS == "darwin" {
			if input.AltSendsEscape || input.KeyReleases {
				t.Fatalf("darwin default fields = AltSendsEscape %v KeyReleases %v, want false/false", input.AltSendsEscape, input.KeyReleases)
			}
		} else if !input.AltSendsEscape || !input.KeyReleases {
			t.Fatalf("%s default fields = AltSendsEscape %v KeyReleases %v, want true/true", runtime.GOOS, input.AltSendsEscape, input.KeyReleases)
		}
	})

	for _, flags := range []string{"1", "2", "4", "8", "9", "16"} {
		t.Run("kitty flags "+flags, func(t *testing.T) {
			s := startView(t, "printf '\\033[>"+flags+"u'; printf 'READY\\r\\n'; cat")
			waitView(t, s, "Kitty keyboard flags "+flags, func() bool {
				return s.KittyKeyboardFlags() != 0 && strings.Contains(s.Contents(), "READY")
			})
			input := (&View{Session: s}).Text(app.TextInputContext{Terminal: true})
			if input == nil {
				t.Fatal("View.Text returned nil for a live terminal")
			}
			if input.AltSendsEscape != altSendsEscape(runtime.GOOS) {
				t.Errorf("AltSendsEscape = %v, want %v", input.AltSendsEscape, altSendsEscape(runtime.GOOS))
			}
			if !input.KeyReleases {
				t.Fatalf("KeyReleases = false with Kitty flags %s for %s", flags, runtime.GOOS)
			}
			if runtime.GOOS == "darwin" && input.AltSendsEscape {
				t.Fatalf("darwin AltSendsEscape changed with Kitty flags %s", flags)
			}
		})
	}
}
