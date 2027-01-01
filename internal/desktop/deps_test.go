package desktop_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// rules are the internal packages each package may import, as
// docs/代码导读.md draws the graph.
var rules = map[string][]string{
	"vivaterm":                   {"vivaterm/internal/desktop"},
	"vivaterm/internal/desktop":  {"vivaterm/internal/action", "vivaterm/internal/cli", "vivaterm/internal/fault", "vivaterm/internal/icons", "vivaterm/internal/layout", "vivaterm/internal/palette", "vivaterm/internal/pane", "vivaterm/internal/profile", "vivaterm/internal/store", "vivaterm/internal/sys", "vivaterm/internal/terminal", "vivaterm/internal/terminal/pty", "vivaterm/internal/termview", "vivaterm/locales"},
	"vivaterm/internal/termview": {"vivaterm/internal/terminal", "vivaterm/internal/terminal/vt"},
	"vivaterm/internal/terminal": {"vivaterm/internal/palette", "vivaterm/internal/terminal/native", "vivaterm/internal/terminal/pty", "vivaterm/internal/terminal/vt"},
	"vivaterm/internal/cli":      {"vivaterm/internal/fault", "vivaterm/internal/mcp", "vivaterm/internal/profile", "vivaterm/internal/store", "vivaterm/internal/sys"},
	"vivaterm/internal/mcp":      {},
	"vivaterm/internal/fault":    {},
	"vivaterm/internal/icons":    {},
	"vivaterm/internal/palette":  {"vivaterm/internal/store"},
	"vivaterm/internal/pane":     {"vivaterm/internal/layout"},
	"vivaterm/internal/layout":   {},
	"vivaterm/internal/profile":  {"vivaterm/internal/store"},
	"vivaterm/internal/store":    {"vivaterm/internal/action"},
	"vivaterm/internal/action":   {"vivaterm/internal/i18n", "vivaterm/locales"},
	"vivaterm/internal/sys":      {"vivaterm/internal/terminal/native"},
	"vivaterm/internal/i18n":     {"vivaterm/locales"},
	"vivaterm/locales":           {},
}

// TestDeps covers the dependency rules: a package imports the internal
// packages the graph allows, and no other.
func TestDeps(t *testing.T) {
	for pkg, allowed := range rules {
		for _, imp := range imports(t, pkg, "") {
			if strings.HasPrefix(imp, "vivaterm/") && !slices.Contains(allowed, imp) {
				t.Errorf("%s imports %s", pkg, imp)
			}
		}
	}
}

// TestPure covers the packages that parse and draw rather than load: they
// read no file and start no process. The rule holds for the test files too: a
// pure package's tests load and write the files the app would, and the package
// itself could then do so unnoticed.
func TestPure(t *testing.T) {
	for _, pkg := range []string{"vivaterm/internal/action", "vivaterm/internal/cli", "vivaterm/internal/fault", "vivaterm/internal/i18n", "vivaterm/internal/icons", "vivaterm/internal/layout", "vivaterm/internal/mcp", "vivaterm/internal/pane", "vivaterm/internal/profile", "vivaterm/internal/store", "vivaterm/internal/palette", "vivaterm/locales"} {
		for _, imp := range imports(t, pkg, "") {
			switch imp {
			case "io/fs", "os", "os/exec", "path/filepath", "golang.org/x/sys/windows/registry":
				t.Errorf("%s imports %s", pkg, imp)
			}
		}
		// io/fs is left out here: testing's os.DirFS and the like are how a
		// test reads a fixture, and a test that does reaches no farther than
		// the directory it was given.
		for _, imp := range imports(t, pkg, "-test") {
			switch imp {
			case "os", "os/exec", "path/filepath", "golang.org/x/sys/windows/registry":
				t.Errorf("%s's tests import %s", pkg, imp)
			}
		}
	}
}

// imports are the packages pkg imports, with -test the ones its tests add.
func imports(t *testing.T, pkg, mode string) []string {
	t.Helper()
	out, err := exec.Command("go", "list", "-f", "{{join .Imports \"\\n\"}}", pkg).Output()
	if err != nil {
		t.Fatalf("go list %s: %v", pkg, err)
	}
	if mode == "-test" {
		out, err = exec.Command("go", "list", "-test", "-f", "{{join .TestImports \"\\n\"}}", pkg).Output()
		if err != nil {
			t.Fatalf("go list -test %s: %v", pkg, err)
		}
	}
	var imports []string
	for _, line := range strings.Split(string(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			imports = append(imports, line)
		}
	}
	return imports
}
