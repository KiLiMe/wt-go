// Command vivabuild assembles a runnable desktop without touching portable data.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"vivaterm/internal/terminal/native"
)

func main() {
	target := flag.String("target", runtime.GOOS, "linux or windows")
	arch := flag.String("arch", runtime.GOARCH, "amd64 or arm64")
	root := flag.String("out", "build/viva", "artifact root")
	flag.Parse()
	if err := build(*target, *arch, *root); err != nil {
		log.Fatal(err)
	}
}

func run(args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// assetsFor lists the files copied beside the executable, keyed by source
// path and valued by the name in the portable directory. Third-party license
// files ship with every build so a portable copy carries them too.
func assetsFor(target, arch string) map[string]string {
	assets := map[string]string{
		"LICENSE":                                        "LICENSE",
		"internal/terminal/LICENSE":                      "MyGo-LICENSE.txt",
		"internal/icons/LICENSE":                         "RemixIcon-LICENSE.txt",
		"internal/icons/NOTICE":                          "RemixIcon-NOTICE.txt",
		"resources/licenses/Viva-LICENSE.txt":            "Viva-LICENSE.txt",
		"resources/licenses/Viva-NOTICE.txt":             "Viva-NOTICE.txt",
		"resources/licenses/Viva-THIRD_PARTY_NOTICES.md": "Viva-THIRD_PARTY_NOTICES.md",
		"resources/licenses/Ghostty-LICENSE.txt":         "Ghostty-LICENSE.txt",
		"resources/licenses/purego-LICENSE.txt":          "purego-LICENSE.txt",
		"resources/licenses/x-sys-LICENSE.txt":           "x-sys-LICENSE.txt",
		"resources/licenses/x-sys-PATENTS.txt":           "x-sys-PATENTS.txt",
		"resources/licenses/x-text-LICENSE.txt":          "x-text-LICENSE.txt",
		"resources/licenses/x-text-PATENTS.txt":          "x-text-PATENTS.txt",
		"resources/licenses/Go-LICENSE.txt":              "Go-LICENSE.txt",
		"resources/data/README.txt":                      "data/README.txt",
		"resources/icon.png":                             "icon.png",
		"resources/icon.svg":                             "icon.svg",
	}
	if target == "linux" {
		assets["resources/vivaterm.desktop"] = "vivaterm.desktop"
	}
	if target == "windows" {
		platform := target + "-" + arch
		for _, file := range []string{"conpty.dll", "OpenConsole.exe", "ConPTY-LICENSE.txt"} {
			rel := filepath.Join("conpty", file)
			assets[filepath.Join("resources", platform, rel)] = rel
		}
	}
	return assets
}

func build(target, arch, root string) error {
	if (target != "linux" && target != "windows") || (arch != "amd64" && arch != "arm64") {
		return fmt.Errorf("unsupported platform %s/%s", target, arch)
	}
	platform := target + "-" + arch
	out := filepath.Join(root, platform)
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	if err := run("run", "./tools/ghostty", "-target", platform, "-out", out); err != nil {
		return err
	}
	exe := "vivaterm"
	assets := assetsFor(target, arch)
	if target == "windows" {
		exe += ".exe"
	}
	lib, err := native.Target(platform)
	if err != nil {
		return err
	}
	files := []string{exe, lib.Name}
	for src, rel := range assets {
		if rel != "data/README.txt" {
			files = append(files, filepath.ToSlash(rel))
		}
		dest := filepath.Join(out, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		if rel == "data/README.txt" {
			if _, err := os.Stat(dest); err == nil {
				continue
			}
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err = os.WriteFile(dest, data, 0644); err != nil {
			return err
		}
	}
	if err := run("tool", "viva", "build", "--target", target, "--arch", arch, "-o", filepath.Join(out, exe)); err != nil {
		return err
	}
	slices.Sort(files)
	return os.WriteFile(filepath.Join(out, ".vivaterm-files"), []byte(strings.Join(files, "\n")+"\n"), 0644)
}
