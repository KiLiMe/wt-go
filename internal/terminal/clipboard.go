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
}

// maxClipboardRequests bounds the queue a program can build before the user
// answers. Reads past it are refused at once so a hostile program cannot grow
// the pending list without limit or leave the terminal waiting on a request
// that was never queued.
const maxClipboardRequests = 16

// readClipboard is the terminal's ClipboardRead effect. A nil hook refuses the
// read; AskClipboard defers an allowed/ask read so the window can prompt; the
// normal path answers synchronously with the clipboard text.
func (s *Session) readClipboard(req vt.ClipboardRead) (vt.ClipboardReply, vt.ClipboardAnswer) {
	// A read carrying another window's paste-event password is not this
	// terminal's to answer; staying silent avoids two windows answering it.
	if req.CanRemember && !req.Granted {
		return vt.ClipboardReply{}, vt.ClipboardRefused
	}
	if s.clipboardDeny {
		return vt.ClipboardReply{}, vt.ClipboardAnswered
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
		if s.clipboardDeny {
			return vt.ClipboardReply{}, vt.ClipboardAnswered
		}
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
	s.clipQueue = append(s.clipQueue, clipboardRequest{
		deferred: d,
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
// window shows one prompt per read, oldest first.
func (s *Session) PendingClipboard() (ClipboardPrompt, bool) {
	s.clipMu.Lock()
	defer s.clipMu.Unlock()
	if len(s.clipQueue) == 0 {
		return ClipboardPrompt{}, false
	}
	p := s.clipQueue[0].prompt
	p.Mimes = append([]string(nil), p.Mimes...)
	return p, true
}

// PendingClipboardCount is how many clipboard reads are waiting.
func (s *Session) PendingClipboardCount() int {
	s.clipMu.Lock()
	defer s.clipMu.Unlock()
	return len(s.clipQueue)
}

// AnswerClipboard answers the oldest pending read, with the clipboard text
// when allow is true and with the library's refusal otherwise. It reports
// whether a read was waiting.
func (s *Session) AnswerClipboard(allow bool) bool {
	s.clipMu.Lock()
	if len(s.clipQueue) == 0 {
		s.clipMu.Unlock()
		return false
	}
	r := s.clipQueue[0]
	copy(s.clipQueue, s.clipQueue[1:])
	s.clipQueue = s.clipQueue[:len(s.clipQueue)-1]
	closed := s.clipClosed
	s.clipMu.Unlock()
	if closed || s.screen == nil || s.closed() {
		return false
	}
	if !allow {
		s.screen.AnswerClipboard(r.deferred, false, nil, nil)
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
	return true
}

// dropClipboard forgets pending reads when the session closes. The library
// only waits for an answer while the session is alive; dropping the queue
// frees the deferred handles without touching a freed terminal.
func (s *Session) dropClipboard() {
	s.clipMu.Lock()
	s.clipClosed = true
	s.clipQueue = nil
	s.clipMu.Unlock()
}
