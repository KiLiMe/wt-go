package fault

import (
	"strings"
	"testing"
)

func TestAll(t *testing.T) {
	all := All()
	if len(all) < 8 {
		t.Fatalf("All() = %v, want every code", all)
	}
	seen := map[Code]bool{}
	for i, c := range all {
		if seen[c] {
			t.Errorf("%s is listed twice", c)
		}
		seen[c] = true
		if i > 0 && all[i-1] >= c {
			t.Errorf("All() is not in order: %s before %s", all[i-1], c)
		}
		if c.Short() == "" {
			t.Errorf("%s has no meaning", c)
		}
		if !c.Known() {
			t.Errorf("%s is in All() but not known", c)
		}
	}
}

func TestKnown(t *testing.T) {
	if Code("E999").Known() {
		t.Error("E999 is not a code this program hands out")
	}
	if !BadSettings.Known() {
		t.Error("E201 is a code")
	}
	for _, c := range []Code{LinuxLib, LinuxDisplay} {
		if !c.Known() || c.Short() == "" {
			t.Errorf("%s should be a known code", c)
		}
	}
	if !strings.Contains(NoFontconfig.Short(), "legacy") {
		t.Errorf("E305 short = %q, want it marked legacy", NoFontconfig.Short())
	}
}

func TestLine(t *testing.T) {
	got := Line(BadField, "font.size must be between 4 and 200")
	for _, want := range []string{"E202", "font.size", "between 4 and 200"} {
		if !strings.Contains(got, want) {
			t.Errorf("Line() = %q, want it to hold %q", got, want)
		}
	}
	if strings.Contains(got, doc) {
		t.Errorf("Line() = %q, want the code and what it means only", got)
	}
	if plain := Line(NoShell, ""); strings.Contains(plain, "()") {
		t.Errorf("Line() = %q, want no empty detail", plain)
	}
}

func TestFind(t *testing.T) {
	lines := []string{
		"2026-11-10T23:00:00+08:00",
		"vivaterm: E203 a keybinding names a key vivaterm cannot read (keybinding \"ctrl++\")",
		"goroutine 1 [running]:",
	}
	got, ok := Find(lines)
	if !ok || !strings.HasPrefix(got, "vivaterm: E203") {
		t.Errorf("Find() = %q, %v, want the fault line", got, ok)
	}
	if _, ok := Find([]string{"vivaterm: nothing is wrong"}); ok {
		t.Error("Find() found a fault in a line that has none")
	}
	if _, ok := In("panic: boom\nvivaterm: E302 the window stopped with a panic\n"); !ok {
		t.Error("In() did not find the fault in a crash log")
	}
}
