package main

// Regression tests for the editor and list findings of the review of
// 2026-12-02.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func editorOn(t *testing.T, a *App, name, content string) (*Editor, string) {
	t.Helper()
	p := filepath.Join(a.tab().Path, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := newEditor(p, 4)
	if err != nil {
		t.Fatal(err)
	}
	a.push(e)
	a.draw()
	return e, p
}

// End in a list without items (an empty submenu) used to index item -1.
func TestEndInAnEmptyList(t *testing.T) {
	a, _ := testApp(t)
	d := a.list("Empty", nil, func(int, ListItem) {})
	key(a, "End")
	key(a, "Home")
	key(a, "PgDn")
	if d.Cursor != 0 {
		t.Fatalf("cursor = %d, want 0", d.Cursor)
	}
}

// Ctrl+Up scrolls; when that pushes the cursor up onto a shorter line the
// column has to follow, or the next character is inserted past its end.
func TestEditorCtrlUpKeepsTheCursorInTheLine(t *testing.T) {
	a, _ := testApp(t)
	var b strings.Builder
	for i := 0; i < 200; i++ {
		if i%2 == 1 {
			b.WriteString(strings.Repeat("x", 40))
		}
		b.WriteString("\n")
	}
	e, _ := editorOn(t, a, "long.txt", b.String())
	for i := 0; i < 60; i++ {
		key(a, "Ctrl+Down")
	}
	key(a, "Ctrl+E") // bottom row of the screen
	if len(e.lines[e.row]) == 0 {
		key(a, "Up")
	}
	key(a, "End")
	for before := e.row; e.row == before; {
		key(a, "Ctrl+Up")
	}
	if e.col > len(e.lines[e.row]) {
		t.Fatalf("column %d in a line of %d", e.col, len(e.lines[e.row]))
	}
	typeText(a, "y") // panicked
	if got := string(e.lines[e.row]); got != "y" {
		t.Fatalf("line = %q", got)
	}
}

// "Replace all" visits every match once, also when what is put in still
// matches, when it is longer or shorter, and when matches lie before the
// place the search started from.
func TestReplaceAllVisitsEachMatchOnce(t *testing.T) {
	for _, c := range []struct {
		text, find, repl, want string
		n                      int
	}{
		{"a foo b\n", "foo", "Foo", "a Foo b\n", 1},
		{"foo foo\nfoo x foo\n", "foo", "FOO", "FOO FOO\nFOO x FOO\n", 4},
		{"aXbXc\nX\n", "x", "xx", "axxbxxc\nxx\n", 3},
		{"aaa aaa\n", "aa", "a", "aa aa\n", 2},
		{"one\ntwo\n", "o", "", "ne\ntw\n", 2},
	} {
		a, _ := testApp(t)
		e, _ := editorOn(t, a, "r.txt", c.text)
		// Start from the last line, so that the earlier matches are only
		// reached by going around.
		e.row, e.col = len(e.lines)-2, 0
		e.search, e.replace = c.find, c.repl
		if !e.find(a, false) {
			t.Fatalf("%q: no match", c.find)
		}
		e.replaceLoop(a, true)
		if got := e.text(); got != c.want {
			t.Errorf("%q -> %q in %q: got %q, want %q", c.find, c.repl, c.text, got, c.want)
		}
		if want := fmt.Sprintf("Replaced %d occurrences", c.n); a.status != want {
			t.Errorf("%q -> %q: status %q, want %q", c.find, c.repl, a.status, want)
		}
		if len(e.undo) != c.n {
			t.Errorf("%q -> %q: %d undo records, want %d", c.find, c.repl, len(e.undo), c.n)
		}
	}
}

// A byte order mark is not part of the text: a Windows-1252 file that has
// one is written back byte for byte, without asking.
func TestEditorKeepsABomBesideWindows1252(t *testing.T) {
	a, _ := testApp(t)
	content := "\xEF\xBB\xBFcaf\xE9\r\n"
	e, p := editorOn(t, a, "bom.txt", content)
	if !e.bom || !e.cp1252 {
		t.Fatalf("bom=%v cp1252=%v", e.bom, e.cp1252)
	}
	key(a, "F2")
	if _, asking := a.top().(*ConfirmDialog); asking {
		t.Fatal("saving an unchanged file asked about the encoding")
	}
	if got, _ := os.ReadFile(p); string(got) != content {
		t.Fatalf("saved %q, want %q", got, content)
	}
}

// What is reported while the editor is open is shown in it, and goes with
// the next key.
func TestEditorShowsMessages(t *testing.T) {
	a, _ := testApp(t)
	e, _ := editorOn(t, a, "m.txt", "hello\n")
	e.search = "absent"
	e.find(a, false)
	a.draw()
	if !strings.Contains(screenText(a), "Not found: absent") {
		t.Fatalf("the message is not on screen:\n%s", screenText(a))
	}
	key(a, "Right")
	if strings.Contains(screenText(a), "Not found") {
		t.Fatal("the message stayed after a key")
	}
	// A save that fails says so.
	e.path = filepath.Join(a.tab().Path, "no", "such", "dir", "m.txt")
	key(a, "F2")
	if !a.statusErr || !strings.Contains(screenText(a), a.status[:20]) {
		t.Fatalf("a failed save shows nothing (status %q)", a.status)
	}
}

// An empty file saved without typing stays empty.
func TestEditorLeavesAnEmptyFileEmpty(t *testing.T) {
	a, _ := testApp(t)
	e, p := editorOn(t, a, "empty.txt", "")
	e.modified = true
	key(a, "F2")
	if got, _ := os.ReadFile(p); len(got) != 0 {
		t.Fatalf("saved %q", got)
	}
	typeText(a, "x")
	key(a, "F2")
	if got, _ := os.ReadFile(p); string(got) != "x\n" {
		t.Fatalf("saved %q, want a line", got)
	}
}

// Closing with Save, when the save has to ask about the encoding first,
// closes once that save has happened.
func TestEditorClosesAfterTheSaveItAskedAbout(t *testing.T) {
	a, _ := testApp(t)
	e, p := editorOn(t, a, "enc.txt", "caf\xE9\n")
	closed := false
	e.OnClose = func(saved bool) { closed = saved }
	typeText(a, "€uro ✓")
	key(a, "Esc")
	key(a, "Enter") // Save
	if _, ok := a.top().(*ConfirmDialog); !ok {
		t.Fatalf("expected the encoding question, got %T", a.top())
	}
	key(a, "Right")
	key(a, "Enter") // Save as UTF-8
	if len(a.dialogs) != 0 || !closed {
		t.Fatalf("editor still open: %d dialogs, closed=%v", len(a.dialogs), closed)
	}
	if got, _ := os.ReadFile(p); !strings.Contains(string(got), "✓") {
		t.Fatalf("saved %q", got)
	}
}

// A file that may not be written is not replaced by renaming over it.
func TestWriteFileSafelyRespectsReadOnly(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ro.txt")
	if err := os.WriteFile(p, []byte("old"), 0o444); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(p, 0o644)
	if os.Geteuid() == 0 {
		t.Skip("root may write anything")
	}
	if err := writeFileSafely(p, []byte("new")); err == nil {
		t.Fatal("a read-only file was replaced")
	}
	if got, _ := os.ReadFile(p); string(got) != "old" {
		t.Fatalf("contents %q", got)
	}
}

// The part of "Replace all" that goes around: matches before the starting
// point, some on the starting row itself, with a replacement of another
// length moving the starting point while the matches ahead of it are
// replaced. Each match is replaced exactly once.
func TestReplaceAllGoesAroundOnce(t *testing.T) {
	for _, c := range []struct {
		text, find, repl string
		row, col         int
		want             string
	}{
		// Start on the second "ab" of the middle row.
		{"ab ab\nab ab ab\nab\n", "ab", "xyz", 1, 3, "xyz xyz\nxyz xyz xyz\nxyz\n"},
		{"ab ab\nab ab ab\nab\n", "ab", "", 1, 3, " \n  \n\n"},
		// A replacement that spans lines, so the starting row moves down.
		{"ab ab\nab ab\n", "ab", "1\n2", 1, 3, "1\n2 1\n2\n1\n2 1\n2\n"},
		// Starting in the middle of nothing: between two matches.
		{"ab-ab-ab\n", "ab", "Q", 0, 2, "Q-Q-Q\n"},
	} {
		a, _ := testApp(t)
		e, _ := editorOn(t, a, "r.txt", c.text)
		e.row, e.col = c.row, c.col
		e.selected = false
		e.search, e.replace = c.find, c.repl
		n := e.replaceAll()
		if got := e.text(); got != c.want {
			t.Errorf("%q -> %q from %d:%d in %q: got %q, want %q", c.find, c.repl, c.row, c.col, c.text, got, c.want)
		}
		if want := strings.Count(c.text, c.find); n != want {
			t.Errorf("%q -> %q from %d:%d: %d replaced, want %d", c.find, c.repl, c.row, c.col, n, want)
		}
	}
	// Nothing to look for replaces nothing.
	a, _ := testApp(t)
	e, _ := editorOn(t, a, "r.txt", "abc\n")
	e.search, e.replace = "", "x"
	if n := e.replaceAll(); n != 0 || e.text() != "abc\n" {
		t.Fatalf("an empty search replaced %d: %q", n, e.text())
	}
}
