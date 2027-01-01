//go:build linux || darwin

package terminal

import (
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"

	"vivaterm/internal/terminal/pty"
)

func terminfoScript(count int) string {
	return fmt.Sprintf("stty raw -echo 2>/dev/null || true; printf 'TERM=%%s\\r\\n' \"$TERM\"; printf '\\033P+q544e\\033\\\\'; dd bs=1 count=%d 2>/dev/null | od -An -tx1; printf '\\r\\nDONE\\r\\n'", count)
}

// TestSessionTerminfoMatchesTERM asks the running terminal for XTGETTCAP TN
// and checks that both the reply and the program's TERM name the same entry.
func TestSessionTerminfoMatchesTERM(t *testing.T) {
	for _, name := range []string{"xterm-256color", "vt100"} {
		t.Run(name, func(t *testing.T) {
			reply := "\x1bP1+r544E=" + strings.ToUpper(hex.EncodeToString([]byte(name))) + "\x1b\\"
			env := append(os.Environ(), "TERM="+name)
			s, err := StartWith(pty.Options{
				Path: "/bin/sh",
				Args: []string{"sh", "-c", terminfoScript(len(reply))},
				Env:  env, Cols: 200, Rows: 20,
			}, Hooks{}, func() {})
			if err != nil {
				t.Skipf("shell unavailable: %v", err)
			}
			defer s.Close()
			waitContent(t, s, "DONE")
			got := strings.Join(strings.Fields(s.Contents()), "")
			if !strings.Contains(got, "TERM="+name) {
				t.Errorf("child TERM missing from %q", got)
			}
			want := hex.EncodeToString([]byte(reply))
			if !strings.Contains(got, want) {
				t.Errorf("XTGETTCAP TN reply hex = %q, want %q (screen %q)", got, want, s.Contents())
			}
		})
	}
}
