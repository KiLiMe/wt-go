package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	for _, target := range []struct{ os, arch string }{{"linux", "amd64"}, {"windows", "amd64"}, {"darwin", "arm64"}} {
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
		if target.os == "darwin" && slices.Contains(names, "conpty/conpty.dll") {
			t.Errorf("darwin assets %v carry Windows ConPTY", names)
		}
	}
}

func TestReplaceDirSwapsBuildAndCleansBackup(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "darwin-arm64")
	if err := os.MkdirAll(filepath.Join(out, "old"), 0755); err != nil {
		t.Fatal(err)
	}
	tmp, err := os.MkdirTemp(root, ".vivaterm-darwin-*")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tmp, "new"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := replaceDir(tmp, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "new")); err != nil {
		t.Fatalf("new tree missing after replace: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "old")); !os.IsNotExist(err) {
		t.Fatalf("old tree survived replace: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !slices.Equal(names, []string{"darwin-arm64"}) {
		t.Fatalf("build root entries = %v, want only darwin-arm64", names)
	}

	fresh := filepath.Join(root, "darwin-amd64")
	src := filepath.Join(root, ".source")
	if err := os.MkdirAll(src, 0755); err != nil {
		t.Fatal(err)
	}
	if err := replaceDir(src, fresh); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("fresh target missing after replace: %v", err)
	}
}

func TestDarwinPackagingRequiresMacOSHost(t *testing.T) {
	for _, host := range []string{"linux", "windows"} {
		err := hostBuildError("darwin", host)
		if err == nil || !strings.Contains(err.Error(), "requires macOS") {
			t.Fatalf("hostBuildError(darwin, %s) = %v, want macOS requirement", host, err)
		}
	}
	if err := hostBuildError("darwin", "darwin"); err != nil {
		t.Fatalf("hostBuildError(darwin, darwin) = %v", err)
	}
	for _, target := range []string{"linux", "windows"} {
		for _, host := range []string{"linux", "windows", "darwin"} {
			if err := hostBuildError(target, host); err != nil {
				t.Fatalf("hostBuildError(%s, %s) = %v", target, host, err)
			}
		}
	}
}
