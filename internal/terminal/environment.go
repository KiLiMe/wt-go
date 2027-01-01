package terminal

import (
	"os"
	"strings"
)

// terminalEnvironment returns the environment passed to the PTY and the
// terminfo entry it reports. It folds repeated TERM entries into one, keeping
// the last non-empty value, and defaults a missing value to xterm-256color.
// The reported terminfo name is the exact TERM the program will read, so
// XTGETTCAP and the child environment agree.
func terminalEnvironment(env []string) ([]string, string) {
	if env == nil {
		env = os.Environ()
	}
	out := make([]string, 0, len(env)+1)
	term := ""
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, "TERM="); ok {
			if value != "" {
				term = value
			}
			continue
		}
		out = append(out, entry)
	}
	if term == "" {
		term = "xterm-256color"
	}
	out = append(out, "TERM="+term)
	return out, term
}
