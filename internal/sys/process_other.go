//go:build !windows && !darwin

package sys

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// statBuffer is the room one line of /proc/<pid>/stat takes: the kernel writes
// a few hundred bytes, and only a process with an absurdly long name or a very
// deep tree comes near this. A scan reads through one of these rather than a
// fresh buffer per process.
const statBuffer = 512

// Processes is every process the machine runs.
func Processes() ([]Proc, error) {
	dirs, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	out := make([]Proc, 0, len(dirs))
	var buf [statBuffer]byte
	for _, d := range dirs {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		p, err := readProc(pid, buf[:])
		if err != nil {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// Subtree is root and the processes under it, which the kernel lists itself:
// /proc/<pid>/task/<tid>/children names what each of a process's threads
// started, so a question about one shell costs a handful of small reads where
// a list of the machine costs one read per process it runs.
func Subtree(root int) ([]Proc, error) {
	var buf [statBuffer]byte
	self, err := readProc(root, buf[:])
	if err != nil {
		return nil, err
	}
	out := []Proc{self}
	seen := map[int]bool{root: true}
	queue := []int{root}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		for _, child := range childrenOf(pid) {
			if seen[child] {
				continue
			}
			seen[child] = true
			p, err := readProc(child, buf[:])
			if err != nil {
				// The process ended between the kernel naming it and this read.
				continue
			}
			out = append(out, p)
			queue = append(queue, child)
		}
	}
	return out, nil
}

// childrenOf names the processes pid started, each once: the kernel writes
// them per thread, so every task the process runs is asked.
func childrenOf(pid int) []int {
	dir := filepath.Join("/proc", strconv.Itoa(pid), "task")
	tasks, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []int
	for _, t := range tasks {
		text, err := os.ReadFile(filepath.Join(dir, t.Name(), "children"))
		if err != nil {
			continue
		}
		for _, f := range strings.Fields(string(text)) {
			if n, err := strconv.Atoi(f); err == nil {
				out = append(out, n)
			}
		}
	}
	return out
}

// statPath is the file the kernel writes what it says about one process to,
// built into dst so that a scan of the machine allocates for the name once and
// not twice.
func statPath(dst []byte, pid int) []byte {
	dst = append(dst, "/proc/"...)
	dst = strconv.AppendInt(dst, int64(pid), 10)
	return append(dst, "/stat"...)
}

// readProc reads what the kernel says about one process through buf, which the
// caller reuses for every process of a scan: the line /proc writes fits one
// buffer, so a scan allocates nothing per process but the name it keeps.
//
// A line that fills the buffer is one procfs cut short rather than reported,
// so it is read again whole, the slow way; that is why the buffer is as large
// as it is.
func readProc(pid int, buf []byte) (Proc, error) {
	var scratch [32]byte
	name := statPath(scratch[:0], pid)
	f, err := os.Open(string(name))
	if err != nil {
		return Proc{}, err
	}
	n, err := f.Read(buf)
	f.Close()
	if n >= len(buf) {
		data, err := os.ReadFile(string(name))
		if err != nil {
			return Proc{}, err
		}
		return parseStat(pid, data)
	}
	if n == 0 {
		if err == nil {
			err = os.ErrInvalid
		}
		return Proc{}, err
	}
	return parseStat(pid, buf[:n])
}

// parseStat reads the three fields the window keeps out of what
// /proc/<pid>/stat holds: the name, the state and the parent. It stops there
// rather than splitting the line into the fifty-odd fields the kernel writes,
// because the rest is accounting the window never asks about and splitting it
// was most of what a scan allocated.
func parseStat(pid int, data []byte) (Proc, error) {
	// The command name sits in parentheses and may hold spaces and parentheses
	// of its own, so the fields after it start past the last ')': the state,
	// then the parent.
	i := bytes.LastIndexByte(data, ')')
	if i < 0 {
		return Proc{}, os.ErrInvalid
	}
	var name string
	if open := bytes.IndexByte(data[:i], '('); open >= 0 {
		// Copied: data is the buffer a whole scan reads through, so a slice of
		// it would leave every Proc of the scan holding the last line read.
		name = string(data[open+1 : i])
	}
	field, rest, ok := nextField(data[i+1:])
	if !ok {
		return Proc{}, os.ErrInvalid
	}
	state := field[0]
	field, _, ok = nextField(rest)
	if !ok {
		return Proc{}, os.ErrInvalid
	}
	parent, ok := atoiBytes(field)
	if !ok {
		return Proc{}, os.ErrInvalid
	}
	return Proc{Pid: pid, Parent: parent, Name: name, State: state}, nil
}

// nextField is the next field of a /proc/<pid>/stat line, and what follows it.
// The fields are separated by one space, but a name before them may end in a
// tab, so both are taken as separators rather than assuming the one.
func nextField(b []byte) (field, rest []byte, ok bool) {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t') {
		b = b[1:]
	}
	i := 0
	for i < len(b) && b[i] != ' ' && b[i] != '\t' {
		i++
	}
	if i == 0 {
		return nil, b, false
	}
	return b[:i], b[i:], true
}

// atoiBytes is a non-negative number written in decimal, without the copy
// strconv.Atoi would make of the field to read it.
func atoiBytes(b []byte) (int, bool) {
	if len(b) == 0 {
		return 0, false
	}
	n := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}
