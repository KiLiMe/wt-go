// Package terminal joins a PTY and a Ghostty emulator without a window dependency.
package terminal

import (
	"bytes"
	"errors"
	"io"
	"runtime"
	"sync"
	"time"

	"vivaterm/internal/terminal/native"
	"vivaterm/internal/terminal/pty"
	"vivaterm/internal/terminal/vt"
)

// Session owns the emulator on the UI thread. The bounded output queue lets
// the PTY apply backpressure without holding a lock across a native call.
type Session struct {
	search             *vt.Search
	searchStatus       SearchStatus
	searchPick         bool
	searchBuf          []vt.Selection
	searchSpans        []SearchSpan
	started            time.Time
	gesture            *vt.Gesture
	mouse              *vt.MouseEncoder
	selecting          bool
	extending          bool
	selectingRect      bool
	pointerX, pointerY float32
	pressed            int
	process            *pty.PTY
	screen             *vt.Terminal
	frame              *vt.RenderState
	keys               *vt.KeyEncoder
	output             chan []byte
	input              chan []byte
	done               chan struct{}
	workers            sync.WaitGroup
	cols, rows, cw, ch int
	exited             chan struct{}
	exitCode           int
	exitErr            error
	onPointer          func(vt.MouseAction)
	// closeGrace is how long Close lets a hangup (SIGHUP / console close)
	// end the program before killing it. Two seconds matches the desktop's
	// window close behaviour; tests may shorten it.
	closeGrace time.Duration

	closeOnce     sync.Once
	askClipboard  bool
	clipboardDeny bool
	clipboardRead func() (string, error)
	// clipboardReadAsync, when set, answers program reads after a background
	// read completes; done must run on the session's owner thread.
	clipboardReadAsync func(func(string, error))
	clipMu             sync.Mutex
	clipQueue          []*clipboardRequest
	clipPreviewQueue   []*clipboardRequest
	clipPreviewBusy    bool
	clipClosed         bool
}

// Hooks are the embedder's answers to what the terminal asks of the desktop:
// clipboard reads and writes, and the title changing. A nil hook refuses the
// request that would need it.
type Hooks struct {
	ClipboardRead func() (string, error)
	// ClipboardReadAsync, when set, takes precedence over ClipboardRead for
	// program reads. It starts a read and returns immediately; done must be
	// called once on the thread that owns the Session with the text or error.
	ClipboardReadAsync func(func(string, error))
	ClipboardWrite     func(string) bool
	// AskClipboard defers clipboard reads to PendingClipboard instead of
	// answering them with ClipboardRead, so the window can ask the user.
	AskClipboard bool
	// ClipboardDeny answers a read with the protocol's refusal even when no
	// ClipboardRead is installed, as the deny policy does; without it a nil
	// reader stays silent so another terminal can answer.
	ClipboardDeny bool
	OnTitle       func()
	// OnPointer, when set, observes each pointer action the session handled.
	OnPointer func(action vt.MouseAction)
}

func Start(o pty.Options, invalidate func()) (*Session, error) {
	return StartWith(o, Hooks{}, invalidate)
}

func StartWith(o pty.Options, hooks Hooks, invalidate func()) (*Session, error) {
	var err error
	if !vt.Loaded() {
		path, err := native.Find()
		if err != nil {
			return nil, err
		}
		if err = vt.Load(path); err != nil {
			return nil, err
		}
	}
	if o.Cols <= 0 || o.Rows <= 0 {
		o.Cols, o.Rows = 80, 24
	}
	env, terminfo := terminalEnvironment(o.Env)
	o.Env = env
	s := &Session{cols: o.Cols, rows: o.Rows, cw: 8, ch: 16, output: make(chan []byte, 16), input: make(chan []byte, 128), done: make(chan struct{}), onPointer: hooks.OnPointer, closeGrace: 2 * time.Second, askClipboard: hooks.AskClipboard, clipboardDeny: hooks.ClipboardDeny, clipboardRead: hooks.ClipboardRead, clipboardReadAsync: hooks.ClipboardReadAsync}
	effects := vt.Effects{Size: func() (int, int, int, int) { return s.cols, s.rows, s.cw, s.ch }}
	if pty.PassesReplies() {
		effects.WritePTY = func(p []byte) { s.send(p) }
	}
	if hooks.OnTitle != nil {
		effects.TitleChanged = hooks.OnTitle
	}
	effects.Clipboard = func(text string, primary bool) bool {
		// The legacy terminal refused primary writes; never let one overwrite
		// the ordinary clipboard or reach the embedder's write hook.
		if primary {
			return false
		}
		return hooks.ClipboardWrite != nil && hooks.ClipboardWrite(text)
	}
	effects.ClipboardRead = s.readClipboard
	s.screen, err = vt.NewTerminal(s.cols, s.rows, effects)
	if err != nil {
		return nil, err
	}
	s.screen.SetImageLimit(vt.DefaultImageLimit)
	s.screen.SetTerminfoName(terminfo)
	// Grapheme clusters take the cells of their width, as in Ghostty and the
	// legacy terminal; a reset restores this default.
	s.screen.SetModeDefault(vt.ModeGraphemes, true)
	defer func() {
		if err != nil {
			s.Close()
		}
	}()
	s.screen.SetColors(vt.RGB{R: 220, G: 222, B: 228}, vt.RGB{R: 22, G: 24, B: 29}, nil, nil)
	s.frame, err = vt.NewRenderState()
	if err != nil {
		return nil, err
	}
	s.keys, err = vt.NewKeyEncoder()
	if err != nil {
		return nil, err
	}
	s.started = time.Now()
	s.gesture, err = vt.NewGesture(uint64(500*time.Millisecond), 5)
	if err != nil {
		return nil, err
	}
	s.mouse, err = vt.NewMouseEncoder()
	if err != nil {
		return nil, err
	}
	s.screen.SetResizePullBack(runtime.GOOS != "windows")
	s.process, err = pty.Start(o)
	if err != nil {
		return nil, err
	}
	// The exit waiter is deliberately outside s.workers: a program can close
	// its stdio and keep running, so waiting for it must never hold up Close.
	s.exited = make(chan struct{})
	go func() {
		code, waitErr := s.process.Wait()
		s.exitCode, s.exitErr = code, waitErr
		// The program can no longer read the answer; drop any pending
		// clipboard read and tell the window its prompt is stale.
		s.dropClipboard()
		close(s.exited)
		invalidate()
	}()
	s.workers.Go(func() {
		defer invalidate()
		defer close(s.output)
		buf := make([]byte, 32768)
		for {
			n, err := s.process.Read(buf)
			if n > 0 {
				select {
				case s.output <- bytes.Clone(buf[:n]):
					invalidate()
				case <-s.done: // Older ConPTY needs the pipe drained while closing.
				}
			}
			if err != nil {
				return
			}
		}
	})
	s.workers.Go(func() {
		for {
			select {
			case <-s.done:
				return
			case b := <-s.input:
				if _, err := io.Copy(s.process, bytes.NewReader(b)); err != nil {
					return
				}
			}
		}
	})
	return s, nil
}

func (s *Session) Close() {
	s.closeOnce.Do(s.close)
}

func (s *Session) close() {
	close(s.done)
	s.dropClipboard()
	if s.process != nil {
		// Close the PTY first: on Unix its master close sends SIGHUP, and on
		// Windows ClosePseudoConsole sends CTRL_CLOSE_EVENT, so a program can
		// run its hangup handler. A program that ignores the hangup is killed
		// after a grace period by a goroutine Close does not wait for.
		_ = s.process.Close()
		s.scheduleKill()
		s.workers.Wait()
	}
	s.endSearch()
	if s.mouse != nil {
		s.mouse.Free()
	}
	if s.gesture != nil {
		s.gesture.Free(s.screen)
	}
	if s.keys != nil {
		s.keys.Free()
	}
	if s.frame != nil {
		s.frame.Free()
	}
	if s.screen != nil {
		s.screen.Free()
	}
}

// scheduleKill starts the grace timer that hangs up a stubborn program. The
// goroutine ends as soon as the process exits, and Close never waits for the
// grace period or for this goroutine.
func (s *Session) scheduleKill() {
	if s.process == nil || s.exited == nil {
		return
	}
	proc, exited := s.process, s.exited
	if s.Ended() {
		return
	}
	grace := s.closeGrace
	if grace <= 0 {
		grace = 2 * time.Second
	}
	go func() {
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case <-exited:
			return
		case <-proc.Exited():
			return
		case <-timer.C:
		}
		// A closed proc.Exited means the process was already reaped, so
		// skipping Kill avoids signalling a PID the system may have reused.
		select {
		case <-exited:
			return
		case <-proc.Exited():
			return
		default:
		}
		_ = proc.Kill()
	}()
}

func (s *Session) send(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	if s.closed() {
		return pty.ErrClosed
	}
	select {
	case s.input <- bytes.Clone(b):
		return nil
	default:
		return errors.New("terminal input queue full")
	}
}

func (s *Session) Text(text string, paste bool) error {
	s.screen.SetSelection(nil)
	s.screen.ScrollToBottom()
	if paste {
		return s.send(vt.EncodePaste(text, s.screen.Mode(vt.ModeBracketedPaste)))
	}
	return s.send([]byte(text))
}

func (s *Session) Key(k vt.KeyEvent) error {
	s.keys.Sync(s.screen, false)
	b := s.keys.Encode(k)
	if len(b) == 0 {
		b = controlKey(k)
	}
	if runtime.GOOS == "windows" && s.screen.KittyKeyboardFlags() != 0 {
		if legacy := legacyKey(s.screen, k); legacy != nil {
			b = legacy
		}
	}
	if len(b) == 0 {
		return nil
	}
	// Releases belong to a key a program asked to see as a pair; they must
	// not clear the selection or scroll the user's viewport.
	if k.Action != vt.KeyRelease {
		s.screen.SetSelection(nil)
		s.screen.ScrollToBottom()
	}
	return s.send(b)
}

func (s *Session) Scroll(rows int) { s.screen.ScrollBy(rows) }

// DefaultColors returns the terminal's configured default colors (before any
// program-set OSC overrides), which a view can use before its first paint.
func (s *Session) DefaultColors() vt.TermColors {
	if s.screen == nil {
		return vt.TermColors{}
	}
	return s.screen.Colors(true)
}

// Scrollbar reports where the viewport is in the screen and its scrollback.
func (s *Session) Scrollbar() vt.Scrollbar {
	if s.screen == nil {
		return vt.Scrollbar{}
	}
	return s.screen.Scrollbar()
}

// closed reports whether the session was closed or its process exited.
func (s *Session) closed() bool {
	select {
	case <-s.done:
		return true
	default:
	}
	select {
	case <-s.exited:
		return true
	default:
		return false
	}
}

// Ended reports whether the program exited, whether or not its stdout closed
// first. The exit status is published before this becomes true.
func (s *Session) Ended() bool {
	if s.exited == nil {
		return false
	}
	select {
	case <-s.exited:
		return true
	default:
		return false
	}
}

// Resize sets the screen in cells and the cell size in device pixels; the
// PTY pixel size and mouse encoder geometry use those same device pixels.
func (s *Session) Resize(cols, rows, cw, ch int) error {
	if s.cols == cols && s.rows == rows && s.cw == cw && s.ch == ch {
		return nil
	}
	if err := s.screen.Resize(cols, rows, cw, ch); err != nil {
		return err
	}
	if err := s.process.Resize(cols, rows, cols*cw, rows*ch); err != nil && !s.closed() {
		return err
	}
	s.cols, s.rows, s.cw, s.ch = cols, rows, cw, ch
	return nil
}

func (s *Session) Contents() string { return s.screen.Text() }

func (s *Session) Title() string           { return s.screen.Title() }
func (s *Session) SetScrollback(bytes int) { s.screen.SetScrollback(bytes) }

// Drain keeps background tabs responsive without building hidden render states.
func (s *Session) Drain() {
	// Consume only the output already queued so a busy shell cannot starve painting.
	for range len(s.output) + 1 {
		select {
		case p, ok := <-s.output:
			if !ok {
				break
			}
			s.screen.Write(p)
			// Deferred replies are safe to write only after Write returns
			// and the library has captured their refusal.
			s.armClipboard()
			continue
		default:
		}
		break
	}
}

func (s *Session) Frame() (*vt.RenderState, error) {
	s.Drain()
	s.driveSearch()
	return s.frame, s.frame.Update(s.screen)
}

func (s *Session) PID() int               { return s.process.Pid() }
func (s *Session) Size() (cols, rows int) { return s.cols, s.rows }

// ExitCode is the process's exit status once it ended, and false while it is
// still running. The window says how a tab ended without waiting for it.
func (s *Session) ExitCode() (int, bool) {
	if s.exited == nil {
		return 0, false
	}
	select {
	case <-s.exited:
		return s.exitCode, s.exitErr == nil
	default:
		return 0, false
	}
}

func (s *Session) Pwd() string           { return s.screen.Pwd() }
func (s *Session) MouseShape() int       { return s.screen.MouseShape() }
func (s *Session) MouseShapeAsked() bool { return s.screen.MouseShapeAsked() }
func (s *Session) MouseTracking() bool   { return s.screen.MouseTracking() }

// KittyKeyboardFlags returns the Kitty keyboard protocol flags the program set.
func (s *Session) KittyKeyboardFlags() int { return s.screen.KittyKeyboardFlags() }

// Placements calls fn with each Kitty graphics placement that shows on the
// current screen.
func (s *Session) Placements(fn func(vt.Placement)) {
	if s.screen != nil {
		s.screen.Placements(fn)
	}
}

// Image returns a Kitty graphics image's pixels, copied.
func (s *Session) Image(id uint32) (vt.Image, bool) {
	if s.screen == nil {
		return vt.Image{}, false
	}
	return s.screen.Image(id)
}

// SetImageLimit sets the Kitty graphics memory budget, zero refusing images.
func (s *Session) SetImageLimit(bytes uint64) {
	if s.screen != nil {
		s.screen.SetImageLimit(bytes)
	}
}

// ImageGeneration returns the generation of a Kitty graphics image, zero when
// it is absent or its pixels have not arrived.
func (s *Session) ImageGeneration(id uint32) uint64 {
	if s.screen == nil {
		return 0
	}
	return s.screen.ImageGeneration(id)
}

// HyperlinkAt returns the OSC 8 URI at a cell of the viewport, or "".
func (s *Session) HyperlinkAt(col, row int) string {
	ref, ok := s.screen.CellAt(col, row)
	if !ok {
		return ""
	}
	return s.screen.Hyperlink(ref)
}

// RowText returns the text and column positions of a viewport row, for link
// detection in the view.
func (s *Session) RowText(row int) ([]rune, []int) { return s.screen.RowText(row) }

// RowTextCells returns a row's text, columns and cell widths (2 for a wide
// character; placeholder width follows its cell) for cross-wrap link matching.
func (s *Session) RowTextCells(row int) ([]rune, []int, []int) { return s.screen.RowTextCells(row) }

// RowWrapped reports whether a viewport row soft-wraps into the next.
func (s *Session) RowWrapped(row int) bool {
	_, wrap := s.screen.Row(row)
	return wrap
}
