package desktop_test

import (
	"os"
	"testing"
)

// TestMain keeps every desktop test's settings, window state and logs in a
// temporary directory, so running the suite never touches the machine's own
// vivaterm configuration.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "vivaterm-test-")
	if err == nil {
		os.Setenv("XDG_CONFIG_HOME", dir)
		os.Setenv("LOCALAPPDATA", dir)
	}
	code := m.Run()
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
	os.Exit(code)
}
