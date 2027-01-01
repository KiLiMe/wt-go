package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestAssetsIncludeThirdPartyLicenses covers the files a portable build must
// carry beside the executable: every asset exists in the source tree, every
// target ships the generic licenses and icons, and Windows also gets ConPTY.
func TestAssetsIncludeThirdPartyLicenses(t *testing.T) {
	root := filepath.Join("..", "..")
	required := []string{
		"LICENSE", "MyGo-LICENSE.txt", "Viva-LICENSE.txt", "Viva-NOTICE.txt",
		"Viva-THIRD_PARTY_NOTICES.md", "Ghostty-LICENSE.txt",
		"purego-LICENSE.txt", "x-sys-LICENSE.txt", "x-sys-PATENTS.txt",
		"x-text-LICENSE.txt", "x-text-PATENTS.txt", "Go-LICENSE.txt",
		"RemixIcon-LICENSE.txt", "RemixIcon-NOTICE.txt", "data/README.txt",
	}
	for _, target := range []struct{ os, arch string }{{"linux", "amd64"}, {"windows", "amd64"}} {
		assets := assetsFor(target.os, target.arch)
		names := make([]string, 0, len(assets))
		for src, rel := range assets {
			names = append(names, filepath.ToSlash(rel))
			if _, err := os.Stat(filepath.Join(root, src)); err != nil {
				t.Errorf("%s/%s asset %s missing at %s: %v", target.os, target.arch, rel, src, err)
			}
		}
		slices.Sort(names)
		for _, want := range required {
			if !slices.Contains(names, want) {
				t.Errorf("%s/%s assets %v lack %q", target.os, target.arch, names, want)
			}
		}
		if target.os == "linux" {
			if !slices.Contains(names, "vivaterm.desktop") {
				t.Errorf("linux assets %v lack vivaterm.desktop", names)
			}
			if slices.Contains(names, "conpty/conpty.dll") {
				t.Errorf("linux assets %v carry Windows ConPTY", names)
			}
		}
		if target.os == "windows" {
			for _, conpty := range []string{"conpty/conpty.dll", "conpty/OpenConsole.exe", "conpty/ConPTY-LICENSE.txt"} {
				if !slices.Contains(names, conpty) {
					t.Errorf("windows assets %v lack %q", names, conpty)
				}
			}
		}
	}
}
