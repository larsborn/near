//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	// (Whatever the console's code page is here: the same as one read.)
	oem := "gr\x81n\r\n"
	if got := string(decode([]byte(oem))) + string(rest()); got != string(decodeConsoleOutput([]byte(oem))) {
		t.Fatalf("code page output: %q", got)
	}
	// A byte held back because it could start a character is not lost when
	// nothing follows.
	decode, rest = newConsoleDecoder()
	if got := string(decode([]byte("a\xC3"))) + string(rest()); len(got) < 2 || got[0] != 'a' {
		t.Fatalf("trailing byte lost: %q", got)
	}
}

// The journal names a directory by the system's own spelling. A root given
// by its short name (as temporary directories are on some machines) or in
// another case is still that root.
func TestCatchUpFindsARootUnderAnotherSpelling(t *testing.T) {
	dir := t.TempDir()
	final := finalPath(dir)
	if final == "" {
		t.Skip("cannot resolve " + dir)
	}
	ix := newIndex()
	ix.roots = []string{dir}
	ix.Build()
	os.WriteFile(filepath.Join(dir, "new.txt"), nil, 0o644)
	for _, spelling := range []string{final, strings.ToUpper(final), strings.ToLower(dir)} {
		if changed := ix.syncDirs([]string{spelling}); changed != 1 && ix.Count() != 1 {
			t.Fatalf("syncDirs(%q) changed %d directories; the index holds %d names", spelling, changed, ix.Count())
		}
	}
	if ix.Count() != 1 {
		t.Fatalf("the index holds %d names, want 1", ix.Count())
	}
	if _, ok := ix.dirs[filepath.Clean(dir)]; !ok {
		t.Fatal("the root is no longer keyed as it was configured")
	}
}
