//go:build linux

package sys

import (
	"sync"
	"testing"
)

func TestProbeLinuxLibraryMissingSafe(t *testing.T) {
	if probeLinuxLibrary("libvivaterm-definitely-missing.so.0") {
		t.Fatal("missing library reported present")
	}
}

func TestProbeLinuxLibraryInstalledRepeatedAndConcurrent(t *testing.T) {
	candidates := []string{"libc.so.6", "libm.so.6", "libxcb.so.1", "libglib-2.0.so.0"}
	var found string
	for _, name := range candidates {
		if probeLinuxLibrary(name) {
			found = name
			break
		}
	}
	if found == "" {
		t.Skip("no candidate system library can be dlopened here")
	}
	for i := 0; i < 4; i++ {
		if !probeLinuxLibrary(found) {
			t.Fatalf("repeated probe of %s failed", found)
		}
	}
	const workers = 12
	var wg sync.WaitGroup
	failures := make(chan string, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !probeLinuxLibrary(found) {
				failures <- found
			}
		}()
	}
	wg.Wait()
	close(failures)
	for name := range failures {
		t.Errorf("concurrent probe of %s failed", name)
	}
}
