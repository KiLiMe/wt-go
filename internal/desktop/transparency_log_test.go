//go:build linux || darwin

package desktop

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

// TestTransparencyApplyLogsActiveWithoutFrame covers the Linux case where Viva
// reports composition only at window creation: changing backgroundOpacity in
// the settings page must log the new state immediately, without waiting for a
// frame callback.
func TestTransparencyApplyLogsActiveWithoutFrame(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openTest(t, opacitySettings(1), "/bin/sh", "-c", opacityScript)
	defer func() { s.Close(); w.Close() }()
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell never printed READY")
	}
	// A compositor-backed window: the static capability is active even while
	// the saved opacity is 1.
	w.transparentActive = true

	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	applyOpacity := func(v float64) {
		settings := w.settings
		settings.BackgroundOpacity = v
		w.apply(settings)
	}
	countActive := func() int {
		return strings.Count(buf.String(), "vivaterm: transparency active")
	}

	applyOpacity(.5)
	if countActive() != 1 || !strings.Contains(buf.String(), "vivaterm: transparency active (backgroundOpacity=0.50)") {
		t.Fatalf("1 -> .5 log = %q, want active 0.50", buf.String())
	}
	applyOpacity(.6)
	if countActive() != 1 || !strings.Contains(buf.String(), "backgroundOpacity=0.50") {
		t.Errorf(".5 -> .6 changed the log: %q", buf.String())
	}
	applyOpacity(1)
	if countActive() != 1 {
		t.Errorf(".6 -> 1 logged transparency: %q", buf.String())
	}
	applyOpacity(.6)
	if countActive() != 2 || !strings.Contains(buf.String(), "vivaterm: transparency active (backgroundOpacity=0.60)") {
		t.Errorf("1 -> .6 did not log the new entry value: %q", buf.String())
	}
}

func TestTransparencyApplyLogsInactiveWithoutFrame(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openTest(t, opacitySettings(1), "/bin/sh", "-c", opacityScript)
	defer func() { s.Close(); w.Close() }()
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell never printed READY")
	}
	// No usable compositor: Viva's capability stays false.
	w.transparentActive = false

	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	applyOpacity := func(v float64) {
		settings := w.settings
		settings.BackgroundOpacity = v
		w.apply(settings)
	}
	countInactive := func() int {
		return strings.Count(buf.String(), "vivaterm: transparency inactive: compositor could not composite the window, drawing opaque")
	}

	applyOpacity(.5)
	if countInactive() != 1 || !strings.Contains(buf.String(), "vivaterm: transparency inactive: compositor could not composite the window, drawing opaque (backgroundOpacity=0.50)") {
		t.Fatalf("inactive 1 -> .5 log = %q, want inactive 0.50", buf.String())
	}
	applyOpacity(.6)
	if countInactive() != 1 || !strings.Contains(buf.String(), "backgroundOpacity=0.50") {
		t.Errorf("inactive .5 -> .6 changed the log: %q", buf.String())
	}
	applyOpacity(1)
	if countInactive() != 1 {
		t.Errorf("inactive .6 -> 1 logged: %q", buf.String())
	}
	applyOpacity(.5)
	if countInactive() != 2 || !strings.Contains(buf.String(), "backgroundOpacity=0.50") {
		t.Errorf("inactive re-enable did not log again: %q", buf.String())
	}
}
