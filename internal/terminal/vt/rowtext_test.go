package vt

import (
	"reflect"
	"testing"
)

func rowCellsOf(t *testing.T, cols, rows int, raw string) (*Terminal, func(int) ([]rune, []int, []int, bool)) {
	t.Helper()
	loadLib(t)
	term, err := NewTerminal(cols, rows, Effects{WritePTY: func([]byte) {}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(term.Free)
	term.Write([]byte(raw))
	return term, func(row int) ([]rune, []int, []int, bool) {
		text, rc, rw := term.RowTextCells(row)
		_, wrap := term.Row(row)
		return text, rc, rw, wrap
	}
}

func TestRowTextCells(t *testing.T) {
	t.Run("empty row", func(t *testing.T) {
		_, cells := rowCellsOf(t, 10, 3, "")
		text, rc, rw, wrap := cells(0)
		if len(text) != 0 || len(rc) != 0 || len(rw) != 0 || wrap {
			t.Fatalf("empty row = %q %v %v wrap=%v", text, rc, rw, wrap)
		}
	})
	t.Run("trailing synthetic spaces vs actual spaces", func(t *testing.T) {
		_, trim := rowCellsOf(t, 10, 2, "abc")
		text, rc, rw, _ := trim(0)
		if string(text) != "abc" || !reflect.DeepEqual(rc, []int{0, 1, 2}) || !reflect.DeepEqual(rw, []int{1, 1, 1}) {
			t.Fatalf("trimmed row = %q %v %v", text, rc, rw)
		}
		_, keep := rowCellsOf(t, 10, 2, "abc\x1b[1;8H   ")
		text, rc, rw, _ = keep(0)
		if string(text) != "abc       " || len(rc) != 10 || rc[9] != 9 || rw[9] != 1 {
			t.Fatalf("kept row = %q cols=%v widths=%v", text, rc, rw)
		}
	})
	t.Run("wide character and tail", func(t *testing.T) {
		_, cells := rowCellsOf(t, 10, 2, "中A")
		text, rc, rw, _ := cells(0)
		if string(text) != "中A" || !reflect.DeepEqual(rc, []int{0, 2}) || !reflect.DeepEqual(rw, []int{2, 1}) {
			t.Fatalf("wide row = %q %v %v", text, rc, rw)
		}
	})
	t.Run("spacer head wraps wide character", func(t *testing.T) {
		_, cells := rowCellsOf(t, 5, 3, "abcd中")
		text, rc, rw, wrap := cells(0)
		if string(text) != "abcd" || !reflect.DeepEqual(rc, []int{0, 1, 2, 3}) || !reflect.DeepEqual(rw, []int{1, 1, 1, 1}) || !wrap {
			t.Fatalf("wrapped row0 = %q %v %v wrap=%v", text, rc, rw, wrap)
		}
		text, rc, rw, _ = cells(1)
		if string(text) != "中" || !reflect.DeepEqual(rc, []int{0}) || !reflect.DeepEqual(rw, []int{2}) {
			t.Fatalf("wrapped row1 = %q %v %v", text, rc, rw)
		}
	})
	t.Run("combining grapheme", func(t *testing.T) {
		_, cells := rowCellsOf(t, 10, 2, "e\u0301x")
		text, rc, rw, _ := cells(0)
		if string(text) != "e\u0301x" || !reflect.DeepEqual(rc, []int{0, 0, 1}) || !reflect.DeepEqual(rw, []int{1, 1, 1}) {
			t.Fatalf("grapheme row = %q %v %v", text, rc, rw)
		}
	})
	t.Run("kitty placeholder", func(t *testing.T) {
		_, cells := rowCellsOf(t, 10, 2, "\U0010EEEE\u0305x")
		text, rc, rw, _ := cells(0)
		if len(text) < 2 || rc[0] != 0 || rw[0] < 1 {
			t.Fatalf("placeholder row = %q cols=%v widths=%v", text, rc, rw)
		}
		if len(text) >= 3 {
			if rc[len(rc)-1] != 1 {
				t.Fatalf("placeholder tail cell x = %v, want 1; text=%q cols=%v widths=%v", rc[len(rc)-1], text, rc, rw)
			}
		}
	})
}
