//go:build linux || darwin

package terminal

import (
	"encoding/base64"
	"strings"
	"testing"
)

func kittyListReply(available string) string {
	const ok = "\x1b]5522;type=read:status=OK\x1b\\"
	const done = "\x1b]5522;type=read:status=DONE\x1b\\"
	data := "\x1b]5522;type=read:status=DATA:mime=Lg=="
	if available != "" {
		raw := base64.StdEncoding.EncodeToString([]byte(available + "\n"))
		data += ";" + raw
	}
	data += "\x1b\\"
	return ok + data + done
}

func TestClipboardReadKittyListOnlyPolicies(t *testing.T) {
	const query = "\033[?5522h\033]5522;type=read;Lg==\033\\"
	const denied = "\x1b]5522;type=read:status=EPERM\x1b\\"
	emptyReply := kittyListReply("")
	textReply := kittyListReply("text/plain")
	for _, tc := range []struct {
		name  string
		hooks Hooks
		want  string
		ask   bool
	}{
		{"ask empty", Hooks{AskClipboard: true, ClipboardRead: func() (string, error) { return "", nil }}, emptyReply, true},
		{"ask text", Hooks{AskClipboard: true, ClipboardRead: func() (string, error) { return "hello", nil }}, textReply, true},
		{"allow empty", Hooks{ClipboardRead: func() (string, error) { return "", nil }}, emptyReply, false},
		{"allow text", Hooks{ClipboardRead: func() (string, error) { return "hello", nil }}, textReply, false},
		{"deny empty", Hooks{ClipboardDeny: true, ClipboardRead: func() (string, error) { return "", nil }}, denied, false},
		{"deny text", Hooks{ClipboardDeny: true, ClipboardRead: func() (string, error) { return "hello", nil }}, denied, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, file := startClipboardScript(t, query, len(tc.want), tc.hooks)
			waitContent(t, s, "READY")
			waitReplyFile(t, file, tc.want)
			if n := s.PendingClipboardCount(); n != 0 {
				t.Fatalf("list-only queued %d prompt(s)", n)
			}
			waitContent(t, s, "DONE")
		})
	}
}

func TestClipboardReadAskUsesCurrentClipboard(t *testing.T) {
	current := "stale"
	hooks := Hooks{AskClipboard: true, ClipboardRead: func() (string, error) { return current, nil }}
	reply := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("fresh")) + "\x1b\\"
	s, file := startClipboardScript(t, "\033]52;c;?\033\\", len(reply), hooks)
	waitContent(t, s, "READY")
	prompt := waitClipboardPending(t, s)
	if prompt.Text != "stale" {
		t.Fatalf("preview = %q, want request-time stale", prompt.Text)
	}
	current = "fresh" // clipboard changes before the user answers
	if !s.AnswerClipboard(true) {
		t.Fatal("answer failed")
	}
	waitReplyFile(t, file, reply)
}

func TestClipboardReadQueueOverflowRefusedImmediately(t *testing.T) {
	const query = "\033]52;c;?\033\\"
	const denied = "\x1b]52;c;\x1b\\"
	hooks := Hooks{AskClipboard: true, ClipboardRead: func() (string, error) { return "hello", nil }}
	out := strings.Repeat(query, maxClipboardRequests+1)
	s, file := startClipboardScriptOpt(t, out, len(denied), hooks, true)
	waitContent(t, s, "READY")
	if n := s.PendingClipboardCount(); n != maxClipboardRequests {
		t.Fatalf("pending = %d, want queue cap %d", n, maxClipboardRequests)
	}
	// The request past the cap is refused at once, so the program reads its
	// empty reply while the first 16 still wait for the user.
	waitReplyFile(t, file, denied)
	waitContent(t, s, "DONE")
}

func TestClipboardReadAllowEmptyKittyIsAllowed(t *testing.T) {
	const query = "\033[?5522h\033]5522;type=read;dGV4dC9wbGFpbg==\033\\"
	want := "\x1b]5522;type=read:status=OK\x1b\\" +
		"\x1b]5522;type=read:status=DONE\x1b\\"
	hooks := Hooks{ClipboardRead: func() (string, error) { return "", nil }}
	s, file := startClipboardScript(t, query, len(want), hooks)
	waitContent(t, s, "READY")
	waitReplyFile(t, file, want)
	waitContent(t, s, "DONE")
}
