//go:build windows

package main

import "testing"

// UTF-8 output stays UTF-8 wherever a read happens to end, and output in
// the console's code page is still converted.
func TestConsoleOutputSplitAnywhere(t *testing.T) {
	full := "grüße schön → fertig\n"
	for cut := 1; cut < len(full); cut++ {
		decode, rest := newConsoleDecoder()
		got := string(decode([]byte(full[:cut]))) + string(decode([]byte(full[cut:]))) + string(rest())
		if got != full {
			t.Fatalf("split at %d: %q", cut, got)
		}
	}
	// One byte at a time.
	decode, rest := newConsoleDecoder()
	got := ""
	for i := 0; i < len(full); i++ {
		got += string(decode([]byte{full[i]}))
	}
	if got += string(rest()); got != full {
		t.Fatalf("byte by byte: %q", got)
	}
	// Code page 437/850: 0x81 is "ü" in both, and no UTF-8.
	decode, rest = newConsoleDecoder()
	if got := string(decode([]byte("gr\x81n\r\n"))) + string(rest()); got != "grün\r\n" {
		t.Fatalf("code page output: %q", got)
	}
	// A byte held back because it could start a character is not lost when
	// nothing follows.
	decode, rest = newConsoleDecoder()
	if got := string(decode([]byte("a\xC3"))) + string(rest()); len(got) < 2 || got[0] != 'a' {
		t.Fatalf("trailing byte lost: %q", got)
	}
}
