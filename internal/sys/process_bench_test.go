//go:build linux

package sys

import (
	"os"
	"strings"
	"testing"
)

// Boundary: what a scan of the process table costs, and the fields it keeps of
// one line of /proc/<pid>/stat. The numbers are the ones docs/性能优化.md
// records: run these before and after a change to the scan.

// TestParseStat covers the part of /proc/<pid>/stat the window keeps. A command
// name may hold spaces and parentheses of its own, so the fields after it are
// found from the last ')', not from the first.
func TestParseStat(t *testing.T) {
	tests := []struct {
		name string
		line string
		want Proc
		bad  bool
	}{
		{
			name: "a plain line",
			line: "4242 (bash) S 1 4242 4242 0 -1 4194560 100 0 0 0 1 1 0 0 20 0 1 0 500 1000 100 18446744073709551615",
			want: Proc{Pid: 7, Parent: 1, Name: "bash", State: 'S'},
		},
		{
			name: "a name with spaces",
			line: "4242 (Web Content) S 42 4242 4242 0 -1 0 0 0 0 0 0 0 0 20 0 1 0 500 0 0",
			want: Proc{Pid: 7, Parent: 42, Name: "Web Content", State: 'S'},
		},
		{
			name: "a name with a parenthesis",
			line: "4242 (a (b) c) R 7 0 0 0 -1 0 0 0 0 0 0 0 0 20 0 1 0 500 0 0",
			want: Proc{Pid: 7, Parent: 7, Name: "a (b) c", State: 'R'},
		},
		{
			name: "a tab where the kernel writes a space",
			line: "4242 (bash)\tS\t9\t0 0 0 -1 0 0 0",
			want: Proc{Pid: 7, Parent: 9, Name: "bash", State: 'S'},
		},
		{
			name: "an empty name",
			line: "4242 () Z 3 0 0 0 -1",
			want: Proc{Pid: 7, Parent: 3, Name: "", State: 'Z'},
		},
		{
			name: "nothing but the name",
			line: "4242 (bash) S",
			bad:  true,
		},
		{
			name: "a parent that is not a number",
			line: "4242 (bash) S xx 0 0",
			bad:  true,
		},
		{
			name: "no parentheses at all",
			line: "4242 bash S 1 0 0",
			bad:  true,
		},
		{
			name: "an empty line",
			line: "",
			bad:  true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := parseStat(7, []byte(tc.line))
			if tc.bad {
				if err == nil {
					t.Fatalf("parseStat(%q) = %v, want an error", tc.line, p)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseStat(%q): %v", tc.line, err)
			}
			if p != tc.want {
				t.Errorf("parseStat(%q) = %v, want %v", tc.line, p, tc.want)
			}
		})
	}
}

// TestProcessesKeepsTheNameReadFromStat covers the buffer a scan reads through:
// the name each Proc keeps has to be its own, not a slice of the line the next
// process of the scan overwrote, and every process the machine runs has one.
func TestProcessesKeepsTheNameReadFromStat(t *testing.T) {
	procs, err := Processes()
	if err != nil {
		t.Fatalf("Processes: %v", err)
	}
	if len(procs) == 0 {
		t.Fatal("Processes read no process at all")
	}
	self := os.Getpid()
	own := procName(t)
	names := make(map[string]bool, len(procs))
	for _, p := range procs {
		if p.Name == "" {
			t.Errorf("process %d has no name", p.Pid)
		}
		if p.Pid == self && p.Name != own {
			t.Errorf("this process is %q, the kernel says %q", p.Name, own)
		}
		names[p.Name] = true
	}
	// A name kept as a slice of the buffer the scan reads through would be the
	// name of the last process read, for every process of the table.
	if len(names) < 2 {
		t.Errorf("every process of the table has the same name %q", procs[0].Name)
	}
}

// procName is the name the kernel gives this process, read the way the kernel
// writes it: in parentheses, and the fields after it start at the last ')'.
func procName(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		t.Fatalf("read /proc/self/stat: %v", err)
	}
	line := string(data)
	open := strings.IndexByte(line, '(')
	shut := strings.LastIndexByte(line, ')')
	if open < 0 || shut < open {
		t.Fatalf("/proc/self/stat holds no name: %q", line)
	}
	return line[open+1 : shut]
}

// BenchmarkProcesses is a scan of the whole table: a read of /proc, then one
// read of a stat file per process. The number of processes a machine runs
// decides what it costs, so read it beside the count the run reports.
func BenchmarkProcesses(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := Processes(); err != nil {
			b.Fatalf("Processes: %v", err)
		}
	}
}

// BenchmarkSubtree is the same question about one shell, answered through the
// child lists the kernel keeps: cheaper than a scan, but linear in the tree
// rather than constant.
func BenchmarkSubtree(b *testing.B) {
	b.ReportAllocs()
	root := os.Getpid()
	for i := 0; i < b.N; i++ {
		if _, err := Subtree(root); err != nil {
			b.Fatalf("Subtree: %v", err)
		}
	}
}

// BenchmarkActivity is what asking about every shell of a window costs, once
// the list is read: one table built for the shells to share, then the questions
// of each of them. It reads no /proc, so it measures the tree walk alone and
// belongs beside BenchmarkProcesses rather than instead of it.
func BenchmarkActivity(b *testing.B) {
	all, shells := benchShells(48, 10)
	table := TableOf(all)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, s := range shells {
			if table.Activity(s) == Busy {
				table.Programs(s)
			}
		}
	}
}

// benchShells is a machine of shells processes, each running a program that
// runs another: a tree deep enough that walking it says something, without
// reading /proc for the machine this test runs on.
func benchShells(shells, perShell int) ([]Proc, []ShellProc) {
	all := make([]Proc, 0, 1+shells*perShell)
	out := make([]ShellProc, 0, shells)
	all = append(all, Proc{Pid: 1, Parent: 0, Name: "systemd", State: 'S'})
	for i := 0; i < shells; i++ {
		shell := 1000 + i*perShell
		all = append(all, Proc{Pid: shell, Parent: 1, Name: "bash", State: 'S'})
		out = append(out, ShellProc{Pid: shell, Name: "bash"})
		parent := shell
		for j := 1; j < perShell; j++ {
			pid := shell + j
			all = append(all, Proc{Pid: pid, Parent: parent, Name: "go", State: 'S'})
			parent = pid
		}
	}
	return all, out
}
