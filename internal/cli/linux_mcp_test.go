package cli

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"vivaterm/internal/fault"
)

func TestMCPLinuxReportToolsAndResources(t *testing.T) {
	server := Server()
	var statusText string
	for _, tool := range server.Tools {
		if tool.Name == "vivaterm_status" {
			text, err := tool.Run(map[string]any{})
			if err != nil {
				t.Fatal(err)
			}
			statusText = text
		}
	}
	if statusText == "" {
		t.Fatal("vivaterm_status tool missing")
	}
	var r Report
	if err := json.Unmarshal([]byte(statusText), &r); err != nil {
		t.Fatal(err)
	}
	hasLinuxCheck := func() bool {
		for _, c := range r.Checks {
			if c.Code == fault.LinuxLib || c.Code == fault.LinuxDisplay {
				return true
			}
		}
		return false
	}
	if runtime.GOOS == "linux" {
		if r.Linux == nil || !hasLinuxCheck() {
			t.Fatalf("MCP status missing Linux report/checks: linux=%+v checks=%+v", r.Linux, r.Checks)
		}
	} else if r.Linux != nil || hasLinuxCheck() {
		t.Errorf("off-Linux MCP status includes Linux data: %+v", r.Linux)
	}
	var diagText string
	for _, resource := range server.Resources {
		if resource.URI == "vivaterm://diag" {
			text, err := resource.Read()
			if err != nil {
				t.Fatal(err)
			}
			diagText = text
		}
	}
	if diagText == "" {
		t.Fatal("vivaterm://diag resource missing")
	}
	if runtime.GOOS == "linux" && (!strings.Contains(diagText, "linux:    backend") || !strings.Contains(diagText, "renderer:")) {
		t.Errorf("MCP diag resource missing Linux lines: %s", diagText)
	}
}
