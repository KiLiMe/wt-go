package app

import (
	"os"
	"testing"

	"wtgo/internal/store"
)

// TestGPUAcceleration covers the setting's handoff to mygo: "off" sets
// MYGO_GPU=0 before the window is made, "auto" leaves the environment alone,
// and a MYGO_GPU a person wrote down for this run wins either way.
func TestGPUAcceleration(t *testing.T) {
	t.Setenv("MYGO_GPU", "")
	gpuAcceleration(store.Settings{GPUAcceleration: "auto"})
	if got := os.Getenv("MYGO_GPU"); got != "" {
		t.Errorf("auto set MYGO_GPU=%q, want it left alone", got)
	}
	gpuAcceleration(store.Settings{GPUAcceleration: "off"})
	if got := os.Getenv("MYGO_GPU"); got != "0" {
		t.Errorf("off left MYGO_GPU=%q, want 0", got)
	}
	t.Setenv("MYGO_GPU", "1")
	gpuAcceleration(store.Settings{GPUAcceleration: "off"})
	if got := os.Getenv("MYGO_GPU"); got != "1" {
		t.Errorf("off overrode MYGO_GPU=%q, want the environment to win", got)
	}
}
