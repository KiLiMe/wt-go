// Command ghostty stages the pinned native library next to a packaged binary.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"vivaterm/internal/terminal/native"
)

func main() {
	target := flag.String("target", runtime.GOOS+"-"+runtime.GOARCH, "platform (os-arch)")
	dir := flag.String("out", "", "directory beside the executable (default: local cache)")
	flag.Parse()
	f, err := native.Target(*target)
	if err != nil {
		log.Fatal(err)
	}
	if *dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			log.Fatal(err)
		}
		*dir = filepath.Join(cache, "vivaterm", "natives", f.SHA256)
	}
	dst := filepath.Join(*dir, f.Name)
	if err := stage(f, dst, filepath.Join("build", *target, f.Name)); err != nil {
		log.Fatal(err)
	}
	fmt.Println(dst)
}

func stage(f native.File, dst string, candidates ...string) error {
	if data, err := os.ReadFile(dst); err == nil {
		return f.Verify(data)
	} else if !os.IsNotExist(err) {
		return err
	}
	data, err := fetch(f, candidates)
	if err != nil {
		return err
	}
	if err = f.Verify(data); err != nil {
		return err
	}
	dir := filepath.Dir(dst)
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ghostty-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Chmod(tmp.Name(), 0755); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

func fetch(f native.File, candidates []string) ([]byte, error) {
	for _, candidate := range candidates {
		if b, err := os.ReadFile(candidate); err == nil && f.Verify(b) == nil {
			return b, nil
		}
	}
	if local, err := native.Find(); err == nil && filepath.Base(local) == f.Name {
		if data, err := os.ReadFile(local); err == nil && f.Verify(data) == nil {
			return data, nil
		}
	}
	client := http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(f.URL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", f.URL, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}
