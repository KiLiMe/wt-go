// Package native resolves the exact Ghostty build used by the VT bindings.
package native

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

//go:embed ghostty.json
var manifest []byte

type File struct{ Name, URL, SHA256 string }

func Target(platform string) (File, error) {
	var m struct {
		Libraries []struct {
			Name  string
			Files map[string]File
		}
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return File{}, err
	}
	for _, lib := range m.Libraries {
		if f, ok := lib.Files[platform]; ok && lib.Name == "libghostty-vt" {
			return f, nil
		}
	}
	return File{}, fmt.Errorf("no libghostty-vt for %s", platform)
}

func (f File) Verify(data []byte) error {
	if fmt.Sprintf("%x", sha256.Sum256(data)) != f.SHA256 {
		return fmt.Errorf("unexpected SHA-256 for %s", f.Name)
	}
	return nil
}

func Find() (string, error) {
	f, err := Target(runtime.GOOS + "-" + runtime.GOARCH)
	if err != nil {
		return "", err
	}
	var paths []string
	if override := os.Getenv("MYGO_GHOSTTY_VT"); override != "" {
		paths = []string{override}
	} else {
		if exe, err := os.Executable(); err == nil {
			paths = append(paths, filepath.Join(filepath.Dir(exe), f.Name))
		}
		if cache, err := os.UserCacheDir(); err == nil {
			paths = append(paths, filepath.Join(cache, "wt-go", "natives", f.SHA256, f.Name))
			paths = append(paths, filepath.Join(cache, "mygo", "natives", f.SHA256, f.Name))
		}
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if err = f.Verify(data); err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		return filepath.Abs(path)
	}
	return "", fmt.Errorf("%w: %s (run go run ./tools/ghostty or set MYGO_GHOSTTY_VT)", os.ErrNotExist, f.Name)
}
