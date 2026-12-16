package main

// Regression tests for the viewer, archive, Find file and menu findings of
// the review of 2026-12-02.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// abandonReads makes every directory read slow and presses Esc into the
// box that then appears, so the read is given up.
func abandonReads(t *testing.T, a *App) {
	t.Helper()
	orig := listDirFn
	t.Cleanup(func() { listDirFn = orig })
	listDirFn = func(path string, showHidden bool, notesFile string) ([]Entry, error) {
		time.Sleep(900 * time.Millisecond)
		return orig(path, showHidden, notesFile)
	}
	go func() {
		time.Sleep(500 * time.Millisecond)
		a.screen.(tcell.SimulationScreen).InjectKey(tcell.KeyEscape, 0, 0)
	}()
}

// Leaving search results or an archive, with the read of the directory
// given up, leaves the panel what it still shows.
func TestLeavingStaysWhenTheReadIsAbandoned(t *testing.T) {
	a, data := testApp(t)
	tab := findTab(t, a, "*.md")
	abandonReads(t, a)
	a.leaveFind(tab)
	if tab.Find == nil {
		t.Fatal("the panel lists search results but no longer says so")
	}

	listDirFn = listDir // fast again for the set-up of the second half
	a, data = testApp(t)
	arc := filepath.Join(data, "a.zip")
	makeZip(t, arc, map[string]string{"docs/x.txt": "x", "top.txt": "t"})
	a.reloadAll()
	tab = a.tab()
	tab.SetCursorOn("a.zip")
	key(a, "Enter")
	if tab.Zip == nil {
		t.Fatal("not inside the archive")
	}
	abandonReads(t, a)
	a.leaveArchive(tab)
	if tab.Zip == nil || tab.Path != arc {
		t.Fatalf("the panel lists the archive but is at %s (zip=%v)", tab.Path, tab.Zip != nil)
	}
	if !a.inArchive("deleting") {
		t.Fatal("actions are no longer refused")
	}
}

// One very long line is wrapped in time proportional to its length.
func TestViewerWrapsALongLineQuickly(t *testing.T) {
	line := strings.Repeat("abcdefghi ", 400*1024/10) // 400 KB
	start := time.Now()
	parts := wrapText(line, 118, true)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("wrapping took %v", d)
	}
	if strings.Join(parts, "") != line {
		t.Fatal("wrapping lost text")
	}
	for _, p := range parts {
		if len(p) > 118 {
			t.Fatalf("a row of %d cells", len(p))
		}
	}
	if got := wrapTextN(line, 118, true, 5); len(got) != 5 {
		t.Fatalf("limit 5 gave %d rows", len(got))
	}
	// Wide characters and a width they do not divide.
	wide := strings.Repeat("世界", 500)
	if got := strings.Join(wrapText(wide, 7, false), ""); got != wide {
		t.Fatal("wrapping wide text lost characters")
	}
}

// PgDn in wrap mode goes on with the first line that was not shown in
// full, not as many lines further as the screen has rows.
func TestViewerPagesByWhatWasShown(t *testing.T) {
	a, _ := testApp(t)
	var b strings.Builder
	for i := 0; i < 60; i++ {
		b.WriteString(strings.Repeat("word ", 60)) // 300 cells: three rows of 120
		b.WriteString("\n")
	}
	v := newViewer("t", b.String(), false)
	a.push(v)
	a.draw()
	rows := v.rows(a)
	perScreen := rows / 3
	key(a, "PgDn")
	if v.Top != perScreen {
		t.Fatalf("after PgDn the top line is %d, want %d (%d rows, 3 per line)", v.Top, perScreen, rows)
	}
	key(a, "PgUp")
	if v.Top != 0 {
		t.Fatalf("after PgUp the top line is %d", v.Top)
	}
}

// Deleting a menu item that points at a menu with a key of its own leaves
// that menu alone.
func TestDeletingAnItemKeepsAMenuWithAKey(t *testing.T) {
	a, _ := testApp(t)
	a.cfg.Menus = []Menu{
		{Name: "Main", Items: []MenuItem{{Title: "Tools", Submenu: "Tools"}, {Title: "Scratch", Submenu: "Scratch"}}},
		{Name: "Tools", Key: "F11", Items: []MenuItem{{Title: "x", Command: "echo x"}}},
		{Name: "Scratch", Items: []MenuItem{{Title: "y", Command: "echo y"}}},
	}
	a.deleteMenuItem("Main", nil, 1)
	key(a, "Enter")
	if a.cfg.menu("Scratch") != nil {
		t.Fatal("a submenu nobody points at any more should go with its item")
	}
	a.deleteMenuItem("Main", nil, 0)
	key(a, "Enter")
	if a.cfg.menu("Tools") == nil {
		t.Fatal("the menu bound to F11 was deleted with the item that pointed at it")
	}
}

// ESC ( B, which tput sgr0 sends, is three bytes and prints nothing.
func TestConsoleSkipsCharsetEscapes(t *testing.T) {
	c := newConsole(tcell.StyleDefault, 100)
	c.Feed([]byte("a\x1b(Bb\x1b)0c\x1b=d\n"))
	if got := strings.TrimSpace(c.Text()); got != "abcd" {
		t.Fatalf("console shows %q", got)
	}
}

// Find file with text does not hang on something that is not a file, and
// Esc is seen while a large file is being read.
func TestFindContentStopsInsideAFile(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.bin")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(64 << 20); err != nil { // sparse where the file system allows
		t.Skip(err)
	}
	f.Close()
	m, err := newFindMatcher(findSpec{Masks: "*", Text: "needle"}, ".near-notes")
	if err != nil {
		t.Fatal(err)
	}
	asked := 0
	m.poll = func(string) bool { asked++; return asked < 2 }
	if m.contains(big) {
		t.Fatal("found text in an empty file")
	}
	if !m.stopped || asked != 2 {
		t.Fatalf("stopped=%v after %d polls", m.stopped, asked)
	}
}

// The terminal's answer to a paste goes to the input box that asked.
func TestTerminalClipboardReachesADialog(t *testing.T) {
	a, _ := testApp(t)
	a.readClip = nil // no system clipboard: the terminal has to be asked
	key(a, "F7")
	d, ok := a.top().(*InputDialog)
	if !ok {
		t.Fatalf("expected an input box, got %T", a.top())
	}
	key(a, "Ctrl+V")
	if a.clipTarget != d.Edit {
		t.Fatal("the box did not register for the answer")
	}
	a.handleEvent(tcell.NewEventClipboard([]byte("pasted\nsecond line")))
	if got := d.Edit.String(); got != "pasted" {
		t.Fatalf("the box holds %q", got)
	}
}

// An input box that asked the terminal and never got an answer does not
// take the answer meant for a later paste in the editor.
func TestTerminalClipboardGoesToTheLastAsker(t *testing.T) {
	a, _ := testApp(t)
	a.readClip = nil
	key(a, "F7")
	key(a, "Ctrl+V") // no answer comes
	key(a, "Esc")
	e, _ := editorOn(t, a, "paste.txt", "")
	key(a, "Ctrl+V")
	a.handleEvent(tcell.NewEventClipboard([]byte("for the editor")))
	if got := e.text(); !strings.Contains(got, "for the editor") {
		t.Fatalf("the editor holds %q; the answer went to the closed box", got)
	}
}
