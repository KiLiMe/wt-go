//go:build linux || darwin

package desktop

import (
	"errors"
	"os"
	"testing"

	"github.com/vivaui/viva/headless"

	"wtgo/internal/store"
	"wtgo/locales"
)

func TestChrome(t *testing.T) {
	cfg := store.Default()
	cfg.Language = "zh-Hans"
	cfg.TabWidth = "compact"
	w, err := Open(cfg, []string{"/bin/sh", "-c", `printf 'hello\n'; cat`})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("MYGO_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	s, err := headless.Open(w.Config(), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(s.Frame())
	check(s.ClickLabel(locales.NewTab()))
	check(s.Frame())
	check(s.ClickLabel(locales.Profiles()))
	check(s.Frame())
	if !w.menu {
		t.Fatal("profiles closed")
	}
	check(s.Keys("esc"))
	check(s.Frame())
	check(s.ClickLabel(locales.Settings()))
	check(s.Frame())
	check(s.ClickLabel(locales.Appearance()))
	check(s.Frame())
	check(s.ClickLabel(locales.TabWidth() + " ›"))
	check(s.Frame())
	if w.prefs.draft.TabWidth != "equal" {
		t.Fatal("equal widths")
	}
	cfg.ColorScheme = "Solarized Light"
	w.apply(cfg)
	check(s.Frame())
	check(s.Resize(360, 260))
	check(s.Frame())
	check(s.ClickLabel(locales.Cancel()))
	check(s.Frame())
	if w.settings.TabWidth != "compact" || w.prefs != nil {
		t.Fatal("draft not discarded")
	}
}
