package terminal

import (
	"strings"
	"testing"
)

func TestTerminalEnvironment(t *testing.T) {
	cases := []struct {
		name string
		env  []string
		term string
	}{
		{"missing TERM", []string{"PATH=/bin"}, "xterm-256color"},
		{"empty TERM", []string{"TERM=", "PATH=/bin"}, "xterm-256color"},
		{"custom TERM", []string{"TERM=vt100"}, "vt100"},
		{"last TERM wins", []string{"TERM=vt100", "TERM=screen-256color"}, "screen-256color"},
		{"empty duplicate keeps last valid TERM", []string{"TERM=vt100", "TERM="}, "vt100"},
		{"duplicate folds to one", []string{"TERM=vt100", "PATH=/bin", "TERM=screen-256color"}, "screen-256color"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := append([]string(nil), tc.env...)
			out, term := terminalEnvironment(tc.env)
			if term != tc.term {
				t.Fatalf("term = %q, want %q", term, tc.term)
			}
			if strings.Join(tc.env, "\x00") != strings.Join(original, "\x00") {
				t.Fatal("terminalEnvironment modified the caller's environment")
			}
			count := 0
			got := ""
			for _, entry := range out {
				if strings.HasPrefix(entry, "TERM=") {
					count++
					got = entry
				}
			}
			if count != 1 {
				t.Fatalf("TERM entries = %d in %q, want exactly one", count, out)
			}
			if got != "TERM="+tc.term {
				t.Fatalf("TERM entry = %q, want TERM=%s (env %q)", got, tc.term, out)
			}
		})
	}
	t.Run("nil env inherits empty TERM as default", func(t *testing.T) {
		t.Setenv("TERM", "")
		out, term := terminalEnvironment(nil)
		if term != "xterm-256color" {
			t.Fatalf("term = %q, want xterm-256color", term)
		}
		checkSingleTerm(t, out, "xterm-256color")
	})
	t.Run("nil env inherits non-empty TERM", func(t *testing.T) {
		t.Setenv("TERM", "screen-256color")
		out, term := terminalEnvironment(nil)
		if term != "screen-256color" {
			t.Fatalf("term = %q, want screen-256color", term)
		}
		checkSingleTerm(t, out, "screen-256color")
	})
}

func checkSingleTerm(t *testing.T, env []string, want string) {
	t.Helper()
	count := 0
	got := ""
	for _, entry := range env {
		if strings.HasPrefix(entry, "TERM=") {
			count++
			got = entry
		}
	}
	if count != 1 || got != "TERM="+want {
		t.Fatalf("TERM entries in %q = %q (%d), want single TERM=%s", env, got, count, want)
	}
}
