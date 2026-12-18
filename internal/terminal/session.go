// Package terminal joins a PTY and a Ghostty emulator without a window dependency.
package terminal

import (
	"bytes"
	"errors"
	"io"
	"runtime"
	"sync"
	"time"

	"wtgo/internal/terminal/native"
	"wtgo/internal/terminal/pty"
	"wtgo/internal/terminal/vt"
)

// Session owns the emulator on the UI thread. The bounded output queue lets
// the PTY apply backpressure without holding a lock across a native call.
type Session struct {
	search             *vt.Search
	started            time.Time
	gesture            *vt.Gesture
	mouse              *vt.MouseEncoder
	selecting          bool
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
	ended              bool
}

func Start(o pty.Options, invalidate func()) (*Session, error) {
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
	s := &Session{cols: o.Cols, rows: o.Rows, cw: 8, ch: 16, output: make(chan []byte, 16), input: make(chan []byte, 128), done: make(chan struct{})}
	effects := vt.Effects{Size: func() (int, int, int, int) { return s.cols, s.rows, s.cw, s.ch }}
	if pty.PassesReplies() {
		effects.WritePTY = func(p []byte) { s.send(p) }
	}
	s.screen, err = vt.NewTerminal(s.cols, s.rows, effects)
	if err != nil {
		return nil, err
	}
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
	select {
	case <-s.done:
		return
	default:
		close(s.done)
	}
	if s.process != nil {
		s.process.Close()
		s.workers.Wait()
	}
	if s.search != nil {
		s.search.Free()
	}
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

func (s *Session) send(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	if s.ended {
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
	s.screen.SetSelection(nil)
	s.screen.ScrollToBottom()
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
	return s.send(b)
}

func (s *Session) Scroll(rows int) { s.screen.ScrollBy(rows) }

func (s *Session) Ended() bool { return s.ended }

func (s *Session) Resize(cols, rows, cw, ch int) error {
	if s.cols == cols && s.rows == rows && s.cw == cw && s.ch == ch {
		return nil
	}
	if err := s.screen.Resize(cols, rows, cw, ch); err != nil {
		return err
	}
	if err := s.process.Resize(cols, rows, cols*cw, rows*ch); err != nil && !s.ended {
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
				s.ended = true
				break
			}
			s.screen.Write(p)
			continue
		default:
		}
		break
	}
}

func (s *Session) Frame() (*vt.RenderState, error) {
	s.Drain()
	return s.frame, s.frame.Update(s.screen)
}

func (s *Session) PID() int { return s.process.Pid() }
