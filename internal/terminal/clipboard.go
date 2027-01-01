package terminal

import (
	"strings"

	"vivaterm/internal/terminal/vt"
)

// ClipboardPrompt is a program's deferred clipboard read, as the window shows
// it to the user. Text is the clipboard when the program asked; Mimes, List
// and Primary are what the program requested.
type ClipboardPrompt struct {
	Text    string
	Mimes   []string
	List    bool
	Primary bool
}

// clipboardRequest is one queued read. The deferred handle is filled by the
// library with the refusal it wrote while Terminal.Write ran; an answer then
// replaces that refusal with the reply or writes it again.
type clipboardRequest struct {
	deferred *vt.DeferredClipboardRead
	prompt   ClipboardPrompt
	// askPrompt marks an ask-policy read that needs a user prompt; list-only
	// Kitty reads and allow-policy reads answer without asking.
	askPrompt  bool
	policyAsk  bool
	answering  bool
	previewOK  bool
	answerSent bool
	// deny marks a primary refusal queued behind earlier deferred reads so
	// protocol replies keep request order; it never reads the clipboard.
	deny bool
}

// maxClipboardRequests bounds the queue a program can build before the user
// answers or its answer read completes. Reads past it are refused at once so
// a hostile program cannot grow the pending list without limit or leave the
// terminal waiting on a request that was never queued.
const maxClipboardRequests = 16

// readClipboard is the terminal's ClipboardRead effect. A nil hook refuses the
// read; AskClipboard defers an allowed/ask read so the window can prompt; the
// normal path answers synchronously with the clipboard text. When an async
// reader is installed, every allowed read is deferred and answered after the
// reader completes, so a slow clipboard owner never blocks the UI thread.
func (s *Session) readClipboard(req vt.ClipboardRead) (vt.ClipboardReply, vt.ClipboardAnswer) {
	// A read carrying another window's paste-event password is not this
	// terminal's to answer; staying silent avoids two windows answering it.
	if req.CanRemember && !req.Granted {
		return vt.ClipboardReply{}, vt.ClipboardRefused
	}
	// Primary selection requests are refused under every policy, as the legacy
	// terminal refused primary writes: reading PRIMARY as CLIPBOARD would hand
	// out the wrong selection. The refusal is explicit (empty OSC 52 reply,
	// EPERM for Kitty), never an empty successful read of CLIPBOARD. Behind an
	// earlier deferred read it queues its refusal so replies stay in order.
	if req.Primary {
		return s.refusePrimary()
	}
	if s.clipboardDeny {
		return vt.ClipboardReply{}, vt.ClipboardAnswered
	}
	if s.clipboardReadAsync != nil {
		return s.readClipboardAsync(req)
	}
	text := ""
	if s.clipboardRead != nil {
		var err error
		text, err = s.clipboardRead()
		if err != nil {
			if !s.askClipboard {
				return vt.ClipboardReply{}, vt.ClipboardAnswered
			}
			text = ""
		}
	} else if !s.askClipboard {
		return vt.ClipboardReply{}, vt.ClipboardRefused
	}
	if !s.askClipboard {
		contents, available := clipboardReply(req.Mimes, req.List, text)
		return vt.ClipboardReply{Contents: contents, Available: available, Allowed: true}, vt.ClipboardAnswered
	}
	// A listing of available types carries no data and is served without
	// asking, as main's terminal does. An empty clipboard is a successful
	// empty list, not a refusal.
	if req.List && len(req.Mimes) == 0 {
		_, available := clipboardReply(req.Mimes, true, text)
		return vt.ClipboardReply{Available: available, Allowed: true}, vt.ClipboardAnswered
	}
	s.clipMu.Lock()
	if s.clipClosed {
		s.clipMu.Unlock()
		return vt.ClipboardReply{}, vt.ClipboardRefused
	}
	if len(s.clipQueue) >= maxClipboardRequests {
		s.clipMu.Unlock()
		return vt.ClipboardReply{}, vt.ClipboardAnswered
	}
	d := &vt.DeferredClipboardRead{}
	s.clipQueue = append(s.clipQueue, &clipboardRequest{
		deferred:  d,
		askPrompt: true,
		policyAsk: true,
		previewOK: true,
		prompt: ClipboardPrompt{
			Text:    text,
			Mimes:   append([]string(nil), req.Mimes...),
			List:    req.List,
			Primary: req.Primary,
		},
	})
	s.clipMu.Unlock()
	return vt.ClipboardReply{Deferred: d}, vt.ClipboardDeferred
}

// readClipboardAsync queues an allowed read whose answer waits for the
// asynchronous reader. Preview reads (ask mode) start as each request arrives;
// answer reads run one at a time in queue order, so OSC 52 replies keep their
// order without a synchronous clipboard call on the UI thread.
func (s *Session) readClipboardAsync(req vt.ClipboardRead) (vt.ClipboardReply, vt.ClipboardAnswer) {
	s.clipMu.Lock()
	if s.clipClosed {
		s.clipMu.Unlock()
		return vt.ClipboardReply{}, vt.ClipboardRefused
	}
	if len(s.clipQueue) >= maxClipboardRequests {
		s.clipMu.Unlock()
		return vt.ClipboardReply{}, vt.ClipboardAnswered
	}
	d := &vt.DeferredClipboardRead{}
	askPrompt := s.askClipboard && !(req.List && len(req.Mimes) == 0)
	r := &clipboardRequest{
		deferred:  d,
		askPrompt: askPrompt,
		policyAsk: s.askClipboard,
		previewOK: !askPrompt,
		prompt: ClipboardPrompt{
			Mimes:   append([]string(nil), req.Mimes...),
			List:    req.List,
			Primary: req.Primary,
		},
	}
	s.clipQueue = append(s.clipQueue, r)
	if askPrompt {
		s.clipPreviewQueue = append(s.clipPreviewQueue, r)
	}
	s.clipMu.Unlock()
	// Answer and preview reads start from armClipboard after Terminal.Write
	// returns, once the library has captured the deferred refusal.
	return vt.ClipboardReply{Deferred: d}, vt.ClipboardDeferred
}

// refusePrimary answers a primary read refusal. With no queued deferred read
// it refuses at once; behind one it queues an ordered refusal so protocol
// replies keep their request order.
func (s *Session) refusePrimary() (vt.ClipboardReply, vt.ClipboardAnswer) {
	s.clipMu.Lock()
	if s.clipClosed || len(s.clipQueue) == 0 {
		s.clipMu.Unlock()
		return vt.ClipboardReply{}, vt.ClipboardAnswered
	}
	if len(s.clipQueue) >= maxClipboardRequests {
		s.clipMu.Unlock()
		return vt.ClipboardReply{}, vt.ClipboardAnswered
	}
	d := &vt.DeferredClipboardRead{}
	s.clipQueue = append(s.clipQueue, &clipboardRequest{deferred: d, deny: true, previewOK: true})
	s.clipMu.Unlock()
	return vt.ClipboardReply{Deferred: d}, vt.ClipboardDeferred
}

// armClipboard starts queued work once Terminal.Write has returned: the
// binding captures each deferred read's refusal only after the ClipboardRead
// callback returns, so answering before that would corrupt the protocol.
func (s *Session) armClipboard() {
	s.drainDeniedClipboard()
	s.startClipboardPreviews()
	s.advanceClipboard()
}

// drainDeniedClipboard writes queued primary refusals at the front of the
// queue. It runs after Write returns or after a prompt answer advances the
// queue.
func (s *Session) drainDeniedClipboard() {
	for {
		s.clipMu.Lock()
		if s.clipClosed || len(s.clipQueue) == 0 || !s.clipQueue[0].deny {
			s.clipMu.Unlock()
			return
		}
		r := s.clipQueue[0]
		s.clipQueue = s.clipQueue[1:]
		s.clipMu.Unlock()
		if s.screen != nil && !s.closed() {
			s.screen.AnswerClipboard(r.deferred, false, nil, nil)
		}
	}
}

// startClipboardPreviews reads the preview text for queued ask prompts one at
// a time in arrival order. A preview starts as its request arrives and never
// waits for the user answer; its text is the snapshot the prompt shows, while
// allowing the read rereads the clipboard then.
func (s *Session) startClipboardPreviews() {
	s.clipMu.Lock()
	if s.clipClosed || s.clipPreviewBusy || len(s.clipPreviewQueue) == 0 {
		s.clipMu.Unlock()
		return
	}
	r := s.clipPreviewQueue[0]
	s.clipPreviewQueue = s.clipPreviewQueue[1:]
	s.clipPreviewBusy = true
	s.clipMu.Unlock()
	s.startClipboardRead(func(text string, err error) {
		s.clipMu.Lock()
		if s.clipClosed {
			s.clipPreviewBusy = false
			s.clipMu.Unlock()
			return
		}
		s.clipPreviewBusy = false
		if err != nil {
			text = ""
		}
		r.prompt.Text = text
		r.previewOK = true
		s.clipMu.Unlock()
		s.startClipboardPreviews()
	})
}

// advanceClipboard starts the answer read for the queue's front automatic
// read, or waits when the front is a prompt, preserving reply order.
func (s *Session) advanceClipboard() {
	s.drainDeniedClipboard()
	s.clipMu.Lock()
	if s.clipClosed || len(s.clipQueue) == 0 {
		s.clipMu.Unlock()
		return
	}
	r := s.clipQueue[0]
	if r.askPrompt || r.answerSent {
		s.clipMu.Unlock()
		return
	}
	r.answerSent = true
	s.clipMu.Unlock()
	s.startClipboardRead(func(text string, err error) {
		s.finishClipboardAnswer(r, text, err)
	})
}

func (s *Session) startClipboardRead(done func(string, error)) {
	if s.clipboardReadAsync == nil {
		done("", nil)
		return
	}
	s.clipboardReadAsync(done)
}

// finishClipboardAnswer consumes the queue's front read once its async answer
// read completed and writes the encoded reply, or the protocol's refusal when
// an allow-policy read failed.
func (s *Session) finishClipboardAnswer(r *clipboardRequest, text string, err error) {
	s.clipMu.Lock()
	if s.clipClosed || len(s.clipQueue) == 0 || s.clipQueue[0] != r {
		s.clipMu.Unlock()
		return
	}
	s.clipQueue = s.clipQueue[1:]
	closed := s.clipClosed
	mimes := r.prompt.Mimes
	list := r.prompt.List
	policyAsk := r.policyAsk
	d := r.deferred
	s.clipMu.Unlock()
	if closed || s.screen == nil || s.closed() {
		return
	}
	if err != nil {
		if !policyAsk {
			s.screen.AnswerClipboard(d, false, nil, nil)
			s.advanceClipboard()
			return
		}
		text = ""
	}
	contents, available := clipboardReply(mimes, list, text)
	s.screen.AnswerClipboard(d, true, contents, available)
	s.advanceClipboard()
}

// clipboardReply maps the clipboard text to the MIME types the program asked
// for. An OSC 52 read names no types but means text/plain. The clipboard only
// has text to offer here, so an empty clipboard has no available types; the
// caller marks the answer Allowed so a list request is still a successful
// empty list.
func clipboardReply(mimes []string, list bool, text string) (contents map[string][]byte, available []string) {
	asked := mimes
	if len(asked) == 0 && !list {
		asked = []string{"text/plain"}
	}
	contents = make(map[string][]byte, len(asked))
	for _, mime := range asked {
		if mime == "text/plain" || strings.HasPrefix(mime, "text/plain") {
			contents[mime] = []byte(text)
		}
	}
	if list && text != "" {
		available = []string{"text/plain"}
	}
	return contents, available
}

// PendingClipboard returns the oldest clipboard read waiting for the user.
// Reads are answered in order because an OSC 52 reply carries no id: the
// window shows one prompt per read, oldest first. A prompt still waiting for
// its asynchronous preview is hidden until the preview arrives.
func (s *Session) PendingClipboard() (ClipboardPrompt, bool) {
	s.clipMu.Lock()
	defer s.clipMu.Unlock()
	if len(s.clipQueue) == 0 {
		return ClipboardPrompt{}, false
	}
	r := s.clipQueue[0]
	if !r.askPrompt || !r.previewOK || r.answering {
		return ClipboardPrompt{}, false
	}
	p := r.prompt
	p.Mimes = append([]string(nil), p.Mimes...)
	return p, true
}

// PendingClipboardCount is how many clipboard reads are waiting or being
// answered.
func (s *Session) PendingClipboardCount() int {
	s.clipMu.Lock()
	defer s.clipMu.Unlock()
	return len(s.clipQueue)
}

// AnswerClipboard answers the oldest visible prompt: deny writes the refusal
// at once; allow starts an asynchronous reread of the clipboard and answers
// when it completes. It reports whether a prompt was waiting.
func (s *Session) AnswerClipboard(allow bool) bool {
	if s.clipboardReadAsync != nil {
		return s.answerClipboardAsync(allow)
	}
	return s.answerClipboardSync(allow)
}

func (s *Session) answerClipboardSync(allow bool) bool {
	s.clipMu.Lock()
	if len(s.clipQueue) == 0 {
		s.clipMu.Unlock()
		return false
	}
	r := s.clipQueue[0]
	s.clipQueue = s.clipQueue[1:]
	closed := s.clipClosed
	s.clipMu.Unlock()
	if closed || s.screen == nil || s.closed() {
		return false
	}
	if !allow {
		s.screen.AnswerClipboard(r.deferred, false, nil, nil)
		s.drainDeniedClipboard()
		return true
	}
	// The prompt previewed the clipboard when the program asked, but the
	// answer uses what the clipboard holds now, as main's finishRead does.
	text := ""
	if s.clipboardRead != nil {
		if current, err := s.clipboardRead(); err == nil {
			text = current
		}
	}
	contents, available := clipboardReply(r.prompt.Mimes, r.prompt.List, text)
	s.screen.AnswerClipboard(r.deferred, true, contents, available)
	s.drainDeniedClipboard()
	return true
}

func (s *Session) answerClipboardAsync(allow bool) bool {
	s.clipMu.Lock()
	if s.clipClosed || len(s.clipQueue) == 0 {
		s.clipMu.Unlock()
		return false
	}
	r := s.clipQueue[0]
	if !r.askPrompt || !r.previewOK || r.answering {
		s.clipMu.Unlock()
		return false
	}
	if !allow {
		s.clipQueue = s.clipQueue[1:]
		closed := s.clipClosed
		s.clipMu.Unlock()
		if closed || s.screen == nil || s.closed() {
			return false
		}
		s.screen.AnswerClipboard(r.deferred, false, nil, nil)
		s.advanceClipboard()
		return true
	}
	r.answering = true
	r.answerSent = true
	s.clipMu.Unlock()
	s.startClipboardRead(func(text string, err error) {
		s.finishClipboardAnswer(r, text, err)
	})
	return true
}

// AbandonClipboardReads cancels every pending clipboard read from any
// goroutine when the embedder can no longer deliver async results (for
// example its window loop has ended). It clears the queue and marks clipboard
// reads closed under clipMu only: it never touches the screen or writes
// protocol replies, so it is safe alongside Session.Close and screen.Free.
func (s *Session) AbandonClipboardReads() {
	s.clipMu.Lock()
	s.clipClosed = true
	s.clipQueue = nil
	s.clipPreviewQueue = nil
	s.clipPreviewBusy = false
	s.clipMu.Unlock()
}

// dropClipboard forgets pending reads when the session closes. The library
// only waits for an answer while the session is alive; dropping the queue
// frees the deferred handles without touching a freed terminal.
func (s *Session) dropClipboard() { s.AbandonClipboardReads() }
