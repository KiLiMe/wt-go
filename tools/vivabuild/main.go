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
	target := flag.String("target", runtime.GOOS, "linux, windows or darwin")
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

// hostBuildError rejects targets that need a host platform's native toolchain.
// Viva builds macOS through cgo against Cocoa and its Metal bridge refuses to
// cross-compile, so darwin packaging only runs on a macOS host.
func hostBuildError(target, host string) error {
	if target == "darwin" && host != "darwin" {
		return fmt.Errorf("darwin packaging requires macOS: Viva's Cocoa/Metal bridge uses cgo and cannot be cross-compiled")
	}
	return nil
}

func build(target, arch, root string) error {
	if (target != "linux" && target != "windows" && target != "darwin") || (arch != "amd64" && arch != "arm64") {
		return fmt.Errorf("unsupported platform %s/%s", target, arch)
	}
	if err := hostBuildError(target, runtime.GOOS); err != nil {
		return err
	}
	if target == "darwin" {
		return buildDarwin(arch, root)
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

// buildDarwin assembles the unsigned macOS application bundle. Viva's package
// command builds the Cocoa/cgo executable and Info.plist/icon; vivabuild then
// puts the pinned Ghostty dylib beside the executable and the license files in
// Resources. Signing and notarization need an Apple identity and are not done
// here; run viva package directly with credentials for a signed distribution.
func buildDarwin(arch, root string) (err error) {
	platform := "darwin-" + arch
	out := filepath.Join(root, platform)
	parent := filepath.Dir(out)
	_, parentErr := os.Stat(parent)
	parentExisted := parentErr == nil
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	defer func() {
		if err != nil && !parentExisted {
			// Remove only removes an empty parent: a failed first package run
			// leaves neither dist/darwin-<arch> nor an empty dist behind.
			_ = os.Remove(parent)
		}
	}()
	tmp, err := os.MkdirTemp(parent, ".vivaterm-darwin-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	app := filepath.Join(tmp, "vivaterm.app")
	if err := run("tool", "viva", "package", "--target", "darwin", "--arch", arch, "--format", "app", "--no-sign", "-o", app); err != nil {
		return err
	}
	if err := run("run", "./tools/ghostty", "-target", platform, "-out", filepath.Join(app, "Contents", "MacOS")); err != nil {
		return err
	}
	resources := filepath.Join(app, "Contents", "Resources")
	for src, rel := range assetsFor("darwin", arch) {
		// A data directory inside Contents/MacOS would switch the app into
		// portable mode; macOS bundles keep settings in Application Support.
		if rel == "data/README.txt" {
			continue
		}
		if err := copyFile(src, filepath.Join(resources, filepath.FromSlash(rel))); err != nil {
			return err
		}
	}
	if err := writeFileList(tmp); err != nil {
		return err
	}
	return replaceDir(tmp, out)
}

// replaceDir swaps newDir into oldDir while keeping the previous tree until
// the new one is in place, so a failed rename does not destroy the last build.
func replaceDir(newDir, oldDir string) error {
	if _, err := os.Stat(oldDir); os.IsNotExist(err) {
		return os.Rename(newDir, oldDir)
	} else if err != nil {
		return err
	}
	backup, err := os.MkdirTemp(filepath.Dir(oldDir), ".vivaterm-backup-*")
	if err != nil {
		return err
	}
	if err := os.Remove(backup); err != nil {
		return err
	}
	if err := os.Rename(oldDir, backup); err != nil {
		return err
	}
	if err := os.Rename(newDir, oldDir); err != nil {
		_ = os.Rename(backup, oldDir)
		return err
	}
	return os.RemoveAll(backup)
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0644)
}

func writeFileList(out string) error {
	var files []string
	err := filepath.Walk(out, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(out, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == ".vivaterm-files" {
			return nil
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return err
	}
	slices.Sort(files)
	return os.WriteFile(filepath.Join(out, ".vivaterm-files"), []byte(strings.Join(files, "\n")+"\n"), 0644)
}
