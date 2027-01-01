//go:build linux || darwin

package terminal

import (
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// asyncClipboardStub holds the done callbacks of asynchronous clipboard reads
// so a test can complete them on the session owner thread in a chosen order.
type asyncClipboardStub struct {
	mu    sync.Mutex
	calls []func(string, error)
}

func (a *asyncClipboardStub) read(done func(string, error)) {
	a.mu.Lock()
	a.calls = append(a.calls, done)
	a.mu.Unlock()
}

func (a *asyncClipboardStub) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.calls)
}

func (a *asyncClipboardStub) complete(t *testing.T, text string, err error) {
	t.Helper()
	a.mu.Lock()
	if len(a.calls) == 0 {
		a.mu.Unlock()
		t.Fatal("no asynchronous clipboard read was started")
	}
	done := a.calls[0]
	a.calls = a.calls[1:]
	a.mu.Unlock()
	done(text, err)
}

func waitClipboardCalls(t *testing.T, s *Session, stub *asyncClipboardStub, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.Drain()
		if stub.count() >= want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %d async clipboard read(s), got %d; screen %q", want, stub.count(), s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
}

func TestClipboardReadAsyncAllowOrderAndError(t *testing.T) {
	const replyOne = "\x1b]52;c;b25l\x1b\\"
	const replyTwo = "\x1b]52;c;dHdv\x1b\\"
	const denyReply = "\x1b]52;c;\x1b\\"
	stub := &asyncClipboardStub{}
	syncCalled := false
	hooks := Hooks{
		ClipboardReadAsync: stub.read,
		ClipboardRead: func() (string, error) {
			syncCalled = true
			return "wrong", nil
		},
	}
	s, file := startClipboardScript(t, "\033]52;c;?\033\\\033]52;c;?\033\\", len(replyOne+replyTwo), hooks)
	waitContent(t, s, "READY")
	waitClipboardCalls(t, s, stub, 1)
	if _, ok := s.PendingClipboard(); ok {
		t.Fatal("allow-mode read opened a prompt")
	}
	stub.complete(t, "one", nil)
	waitClipboardCalls(t, s, stub, 1)
	stub.complete(t, "two", nil)
	waitReplyFile(t, file, replyOne+replyTwo)
	waitContent(t, s, "DONE")
	if syncCalled {
		t.Fatal("async read path called the synchronous clipboard reader")
	}

	// An allow-policy read failure is answered as a refusal, not an empty
	// successful read.
	stub2 := &asyncClipboardStub{}
	s2, file2 := startClipboardScript(t, "\033]52;c;?\033\\", len(denyReply), Hooks{ClipboardReadAsync: stub2.read})
	waitContent(t, s2, "READY")
	waitClipboardCalls(t, s2, stub2, 1)
	stub2.complete(t, "", errors.New("clipboard unavailable"))
	waitReplyFile(t, file2, denyReply)
	waitContent(t, s2, "DONE")
}

func TestClipboardReadAsyncAskPreviewAndReread(t *testing.T) {
	const denyReply = "\x1b]52;c;\x1b\\"
	const freshReply = "\x1b]52;c;ZnJlc2g=\x1b\\"
	stub := &asyncClipboardStub{}
	hooks := Hooks{AskClipboard: true, ClipboardReadAsync: stub.read}
	s, file := startClipboardScript(t, "\033]52;c;?\033\\", len(freshReply), hooks)
	waitContent(t, s, "READY")
	waitClipboardCalls(t, s, stub, 1)
	if n := s.PendingClipboardCount(); n != 1 {
		t.Fatalf("pending reads = %d, want 1", n)
	}
	if _, ok := s.PendingClipboard(); ok {
		t.Fatal("prompt was visible before its preview read completed")
	}
	stub.complete(t, "stale", nil)
	prompt := waitClipboardPending(t, s)
	if prompt.Text != "stale" || prompt.Primary {
		t.Fatalf("prompt = %+v, want request-time stale preview", prompt)
	}
	if stub.count() != 0 {
		t.Fatalf("an answer read started before the user allowed: %d", stub.count())
	}
	if !s.AnswerClipboard(true) {
		t.Fatal("allow did not accept the prompt")
	}
	waitClipboardCalls(t, s, stub, 1)
	stub.complete(t, "fresh", nil)
	waitReplyFile(t, file, freshReply)
	waitContent(t, s, "DONE")

	stub2 := &asyncClipboardStub{}
	s2, file2 := startClipboardScript(t, "\033]52;c;?\033\\", len(denyReply), Hooks{AskClipboard: true, ClipboardReadAsync: stub2.read})
	waitContent(t, s2, "READY")
	waitClipboardCalls(t, s2, stub2, 1)
	stub2.complete(t, "stale", nil)
	waitClipboardPending(t, s2)
	if !s2.AnswerClipboard(false) {
		t.Fatal("deny did not accept the prompt")
	}
	waitReplyFile(t, file2, denyReply)
	waitContent(t, s2, "DONE")
	if stub2.count() != 0 {
		t.Fatalf("deny started an answer read: %d", stub2.count())
	}
}

func TestClipboardReadAsyncKittyListOnly(t *testing.T) {
	const query = "\033[?5522h\033]5522;type=read;Lg==\033\\"
	for _, tc := range []struct {
		name string
		text string
		err  error
		want string
	}{
		{"empty", "", nil, kittyListReply("")},
		{"text", "hello", nil, kittyListReply("text/plain")},
		{"error", "", errors.New("unavailable"), kittyListReply("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &asyncClipboardStub{}
			s, file := startClipboardScript(t, query, len(tc.want), Hooks{AskClipboard: true, ClipboardReadAsync: stub.read})
			waitContent(t, s, "READY")
			waitClipboardCalls(t, s, stub, 1)
			if _, ok := s.PendingClipboard(); ok {
				t.Fatal("list-only read opened a prompt")
			}
			stub.complete(t, tc.text, tc.err)
			waitReplyFile(t, file, tc.want)
			waitContent(t, s, "DONE")
		})
	}
}

func TestClipboardReadAsyncQueueOverflow(t *testing.T) {
	const query = "\033]52;c;?\033\\"
	const denied = "\x1b]52;c;\x1b\\"
	stub := &asyncClipboardStub{}
	out := strings.Repeat(query, maxClipboardRequests+1)
	s, file := startClipboardScriptOpt(t, out, len(denied), Hooks{ClipboardReadAsync: stub.read}, true)
	waitContent(t, s, "READY")
	waitClipboardCalls(t, s, stub, 1)
	if n := s.PendingClipboardCount(); n != maxClipboardRequests {
		t.Fatalf("pending reads = %d, want queue cap %d", n, maxClipboardRequests)
	}
	// Only one answer read runs at a time; the request past the cap is
	// refused at once.
	waitReplyFile(t, file, denied)
	waitContent(t, s, "DONE")
	if stub.count() != 1 {
		t.Fatalf("pending answer reads = %d, want 1 in flight", stub.count())
	}
}

func TestClipboardPrimaryRequestsNeverUseClipboard(t *testing.T) {
	const oscRead = "\033]52;p;?\033\\"
	const oscReply = "\x1b]52;p;\x1b\\"
	const kittyPrimaryRead = "\033[?5522h\033]5522;type=read:loc=primary:id=x;dGV4dC9wbGFpbg==\033\\"
	const kittyDenied = "\x1b]5522;type=read:status=EPERM:id=x\x1b\\"
	for _, tc := range []struct {
		name  string
		query string
		want  string
		mode  string
	}{
		{"osc allow", oscRead, oscReply, "allow"},
		{"osc ask", oscRead, oscReply, "ask"},
		{"osc deny", oscRead, oscReply, "deny"},
		{"kitty allow", kittyPrimaryRead, kittyDenied, "allow"},
		{"kitty ask", kittyPrimaryRead, kittyDenied, "ask"},
		{"kitty deny", kittyPrimaryRead, kittyDenied, "deny"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &asyncClipboardStub{}
			reads := 0
			hooks := Hooks{
				ClipboardReadAsync: stub.read,
				ClipboardRead: func() (string, error) {
					reads++
					return "hello", nil
				},
				AskClipboard:  tc.mode == "ask",
				ClipboardDeny: tc.mode == "deny",
			}
			if tc.mode == "allow" {
				hooks.ClipboardReadAsync = nil
			}
			s, file := startClipboardScript(t, tc.query, len(tc.want), hooks)
			waitContent(t, s, "READY")
			waitReplyFile(t, file, tc.want)
			waitContent(t, s, "DONE")
			if reads != 0 || stub.count() != 0 {
				t.Fatalf("primary read reached the clipboard reader: sync=%d async=%d", reads, stub.count())
			}
			if n := s.PendingClipboardCount(); n != 0 {
				t.Fatalf("primary read queued %d prompt(s)", n)
			}
		})
	}
}

func TestClipboardPrimaryWriteRefused(t *testing.T) {
	const primaryWrite = "\033]52;p;aGVsbG8=\033\\"
	const primaryClear = "\033]52;p;\033\\"
	const normalWrite = "\033]52;c;d29ybGQ=\033\\"
	var writes []string
	hooks := Hooks{ClipboardWrite: func(text string) bool {
		writes = append(writes, text)
		return true
	}}
	s, _ := startClipboardScript(t, primaryWrite+primaryClear+normalWrite, 0, hooks)
	waitContent(t, s, "DONE")
	if len(writes) != 1 || writes[0] != "world" {
		t.Fatalf("clipboard writes = %q, want only the ordinary clipboard write", writes)
	}
}

func TestClipboardReadAsyncSynchronousCompletionArmed(t *testing.T) {
	const allowReply = "\x1b]52;c;aGVsbG8=\x1b\\"
	calls := 0
	hooks := Hooks{ClipboardReadAsync: func(done func(string, error)) {
		calls++
		done("hello", nil)
	}}
	s, file := startClipboardScript(t, "\033]52;c;?\033\\\033]52;c;?\033\\", len(allowReply+allowReply), hooks)
	waitContent(t, s, "READY")
	waitReplyFile(t, file, allowReply+allowReply)
	waitContent(t, s, "DONE")
	if calls != 2 {
		t.Fatalf("read calls = %d, want 2", calls)
	}
}

func TestClipboardPrimaryOrderedBehindDeferredRead(t *testing.T) {
	const query = "\033]52;c;?\033\\\033]52;p;?\033\\"
	const allowReply = "\x1b]52;c;aGVsbG8=\x1b\\"
	const primaryReply = "\x1b]52;p;\x1b\\"
	stub := &asyncClipboardStub{}
	s, file := startClipboardScript(t, query, len(allowReply+primaryReply), Hooks{AskClipboard: true, ClipboardReadAsync: stub.read})
	waitContent(t, s, "READY")
	waitClipboardCalls(t, s, stub, 1)
	if n := s.PendingClipboardCount(); n != 2 {
		t.Fatalf("queued reads = %d, want 2", n)
	}
	if data, _ := os.ReadFile(file); len(data) != 0 {
		t.Fatalf("queued reads wrote %q before the prompt was answered", data)
	}
	stub.complete(t, "stale", nil)
	waitClipboardPending(t, s)
	if !s.AnswerClipboard(true) {
		t.Fatal("allow did not accept the prompt")
	}
	waitClipboardCalls(t, s, stub, 1)
	stub.complete(t, "hello", nil)
	waitReplyFile(t, file, allowReply+primaryReply)
	waitContent(t, s, "DONE")
}

func TestClipboardKittyPrimaryWriteRefused(t *testing.T) {
	const primaryWrite = "\033]5522;type=write:loc=primary:id=p\033\\" +
		"\033]5522;type=wdata:mime=dGV4dC9wbGFpbg==;QUJD\033\\" +
		"\033]5522;type=wdata\033\\"
	const denied = "\x1b]5522;type=write:status=EPERM:id=p\x1b\\"
	writes := 0
	hooks := Hooks{ClipboardWrite: func(string) bool {
		writes++
		return true
	}}
	s, file := startClipboardScript(t, primaryWrite, len(denied), hooks)
	waitContent(t, s, "READY")
	waitReplyFile(t, file, denied)
	waitContent(t, s, "DONE")
	if writes != 0 {
		t.Fatalf("kitty primary write reached the clipboard hook %d time(s)", writes)
	}

	const normalWrite = "\033]5522;type=write:id=w1\033\\" +
		"\033]5522;type=wdata:mime=dGV4dC9wbGFpbg==;QUJD\033\\" +
		"\033]5522;type=wdata\033\\"
	var got []string
	s2, _ := startClipboardScript(t, normalWrite, 0, Hooks{ClipboardWrite: func(text string) bool {
		got = append(got, text)
		return true
	}})
	waitContent(t, s2, "DONE")
	if len(got) != 1 || got[0] != "ABC" {
		t.Fatalf("kitty ordinary write = %q, want ABC", got)
	}
}

func TestClipboardSessionCloseDropsLateAsyncCallback(t *testing.T) {
	stub := &asyncClipboardStub{}
	s, _ := startClipboardScript(t, "\033]52;c;?\033\\", 17, Hooks{AskClipboard: true, ClipboardReadAsync: stub.read})
	waitContent(t, s, "READY")
	waitClipboardCalls(t, s, stub, 1)
	s.Close()
	if n := s.PendingClipboardCount(); n != 0 {
		t.Fatalf("close left %d pending read(s)", n)
	}
	stub.complete(t, "late", nil)

	stub2 := &asyncClipboardStub{}
	s2, _ := startClipboardScript(t, "\033]52;c;?\033\\", 17, Hooks{ClipboardReadAsync: stub2.read})
	waitContent(t, s2, "READY")
	waitClipboardCalls(t, s2, stub2, 1)
	s2.Close()
	stub2.complete(t, "late", nil)
}

func TestClipboardAnswerConcurrentOnlyOneWins(t *testing.T) {
	const query = "\033]52;c;?\033\\"
	const freshReply = "\x1b]52;c;ZnJlc2g=\x1b\\"
	stub := &asyncClipboardStub{}
	s, file := startClipboardScript(t, query, len(freshReply), Hooks{AskClipboard: true, ClipboardReadAsync: stub.read})
	waitContent(t, s, "READY")
	waitClipboardCalls(t, s, stub, 1)
	stub.complete(t, "stale", nil)
	waitClipboardPending(t, s)
	var wg sync.WaitGroup
	results := make(chan bool, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- s.AnswerClipboard(true)
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for ok := range results {
		if ok {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("concurrent AnswerClipboard wins = %d, want 1", wins)
	}
	waitClipboardCalls(t, s, stub, 1)
	stub.complete(t, "fresh", nil)
	waitReplyFile(t, file, freshReply)
	waitContent(t, s, "DONE")
}
