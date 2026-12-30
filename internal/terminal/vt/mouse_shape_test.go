package vt

import "testing"

func TestMouseShapeAskedAcrossResetAndInvalid(t *testing.T) {
	loadLib(t)
	term, err := NewTerminal(20, 3, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	if term.MouseShapeAsked() {
		t.Fatal("fresh terminal already asked for a shape")
	}
	term.Write([]byte("\x1b]22;pointer\x07"))
	if !term.MouseShapeAsked() || term.MouseShape() != 3 {
		t.Fatalf("OSC 22 pointer: asked=%v shape=%d", term.MouseShapeAsked(), term.MouseShape())
	}
	term.Reset()
	if !term.MouseShapeAsked() || term.MouseShape() != 3 {
		t.Fatalf("Reset lost asked shape: asked=%v shape=%d", term.MouseShapeAsked(), term.MouseShape())
	}
	term.Write([]byte("\x1bc"))
	if !term.MouseShapeAsked() || term.MouseShape() != 3 {
		t.Fatalf("RIS lost asked shape: asked=%v shape=%d", term.MouseShapeAsked(), term.MouseShape())
	}
	// Split across writes, the scanner still sees the valid OSC 22.
	split, err := NewTerminal(20, 3, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer split.Free()
	split.Write([]byte("\x1b]22;po"))
	split.Write([]byte("inter\x07"))
	if !split.MouseShapeAsked() || split.MouseShape() != 3 {
		t.Fatalf("split OSC 22: asked=%v shape=%d", split.MouseShapeAsked(), split.MouseShape())
	}
	// An invalid shape leaves the library at its default text shape and must
	// not be recorded as an explicit override.
	bad, err := NewTerminal(20, 3, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Free()
	bad.Write([]byte("\x1b]22;bogus\x07"))
	if bad.MouseShapeAsked() {
		t.Fatal("invalid OSC 22 shape recorded as asked")
	}
	if bad.MouseShape() != 8 {
		t.Fatalf("invalid OSC 22 changed library shape to %d, want default 8", bad.MouseShape())
	}
}
