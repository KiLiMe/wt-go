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
	"wtgo":                   {"wtgo/internal/desktop"},
	"wtgo/internal/desktop":  {"wtgo/internal/action", "wtgo/internal/cli", "wtgo/internal/fault", "wtgo/internal/icons", "wtgo/internal/layout", "wtgo/internal/palette", "wtgo/internal/pane", "wtgo/internal/profile", "wtgo/internal/store", "wtgo/internal/sys", "wtgo/internal/terminal", "wtgo/internal/terminal/pty", "wtgo/internal/termview", "wtgo/locales"},
	"wtgo/internal/termview": {"wtgo/internal/terminal", "wtgo/internal/terminal/vt"},
	"wtgo/internal/terminal": {"wtgo/internal/palette", "wtgo/internal/terminal/native", "wtgo/internal/terminal/pty", "wtgo/internal/terminal/vt"},
	"wtgo/internal/cli":      {"wtgo/internal/fault", "wtgo/internal/mcp", "wtgo/internal/profile", "wtgo/internal/store", "wtgo/internal/sys"},
	"wtgo/internal/mcp":      {},
	"wtgo/internal/fault":    {},
	"wtgo/internal/icons":    {},
	"wtgo/internal/palette":  {"wtgo/internal/store"},
	"wtgo/internal/pane":     {"wtgo/internal/layout"},
	"wtgo/internal/layout":   {},
	"wtgo/internal/profile":  {"wtgo/internal/store"},
	"wtgo/internal/store":    {"wtgo/internal/action"},
	"wtgo/internal/action":   {"wtgo/internal/i18n", "wtgo/locales"},
	"wtgo/internal/sys":      {"wtgo/internal/terminal/native"},
	"wtgo/internal/i18n":     {"wtgo/locales"},
	"wtgo/locales":           {},
}

// TestDeps covers the dependency rules: a package imports the internal
// packages the graph allows, and no other.
func TestDeps(t *testing.T) {
	for pkg, allowed := range rules {
		for _, imp := range imports(t, pkg, "") {
			if strings.HasPrefix(imp, "wtgo/") && !slices.Contains(allowed, imp) {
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
	for _, pkg := range []string{"wtgo/internal/action", "wtgo/internal/cli", "wtgo/internal/fault", "wtgo/internal/i18n", "wtgo/internal/icons", "wtgo/internal/layout", "wtgo/internal/mcp", "wtgo/internal/pane", "wtgo/internal/profile", "wtgo/internal/store", "wtgo/internal/palette", "wtgo/locales"} {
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
