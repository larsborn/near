package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

var (
	fixOld = time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local)
	fixNew = time.Date(2025, 1, 1, 0, 0, 0, 0, time.Local)
)

func fileAt(t *testing.T, path, text string, when time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return "<" + err.Error() + ">"
	}
	return string(b)
}

// "Only newer" is asked of every file. It used to be decided once from the
// times of the two directories, and then applied to everything inside.
func TestOnlyNewerIsDecidedPerFile(t *testing.T) {
	for _, move := range []bool{false, true} {
		t.Run(map[bool]string{false: "copy", true: "move"}[move], func(t *testing.T) {
			a, data := testApp(t)
			other := a.other().Path
			fileAt(t, filepath.Join(data, "d", "older.txt"), "OLD SOURCE", fixOld)
			fileAt(t, filepath.Join(other, "d", "older.txt"), "NEWER DEST", fixNew)
			fileAt(t, filepath.Join(data, "d", "newer.txt"), "NEW SOURCE", fixNew)
			fileAt(t, filepath.Join(other, "d", "newer.txt"), "OLDER DEST", fixOld)
			fileAt(t, filepath.Join(data, "d", "fresh.txt"), "ONLY IN SOURCE", fixOld)
			// The directory itself looks newer than the destination's.
			os.Chtimes(filepath.Join(other, "d"), fixOld, fixOld)
			os.Chtimes(filepath.Join(data, "d"), fixNew, fixNew)
			a.reloadAll()
			a.tab().SetCursorOn("d")
			a.doCopyOrMove(a.tab(), a.tab().Targets(), other, move, copyOptions{Policy: "Only newer", Background: true})
			waitTransfers(t, a)
			if a.statusErr {
				t.Fatalf("the transfer failed: %s", a.status)
			}
			for name, want := range map[string]string{
				"older.txt": "NEWER DEST",
				"newer.txt": "NEW SOURCE",
				"fresh.txt": "ONLY IN SOURCE",
			} {
				if got := read(t, filepath.Join(other, "d", name)); got != want {
					t.Errorf("destination %s holds %q, want %q", name, got, want)
				}
			}
			if move {
				// What was not newer stays where it was; the rest is gone.
				if got := read(t, filepath.Join(data, "d", "older.txt")); got != "OLD SOURCE" {
					t.Errorf("the file that was not moved is %q", got)
				}
				if _, err := os.Stat(filepath.Join(data, "d", "newer.txt")); !os.IsNotExist(err) {
					t.Errorf("newer.txt should have left the source: %v", err)
				}
			}
		})
	}
}

// Extracting from an archive asks before it replaces a file, with the
// same comparison a copy shows, and honours the dialog's policy.
func TestZipExtractionAsksBeforeOverwriting(t *testing.T) {
	open := func(t *testing.T) (*App, string) {
		a, _, _ := zipApp(t)
		other := a.other().Path
		os.WriteFile(filepath.Join(other, "readme.txt"), []byte("MY OWN FILE"), 0o644)
		a.tab().SetCursorOn("bundle.zip")
		key(a, "Enter")
		a.tab().SetCursorOn("readme.txt")
		return a, filepath.Join(other, "readme.txt")
	}

	a, mine := open(t)
	key(a, "F5")
	key(a, "Enter")
	if _, ok := a.top().(*ConfirmDialog); !ok {
		t.Fatalf("expected the Destination exists box, got %T", a.top())
	}
	if s := screenText(a); !strings.Contains(s, "existing") || !strings.Contains(s, "new") {
		t.Errorf("the box should compare the two:\n%s", s)
	}
	if got := read(t, mine); got != "MY OWN FILE" {
		t.Fatalf("the file was replaced before the answer: %q", got)
	}
	key(a, "Esc")
	if got := read(t, mine); got != "MY OWN FILE" {
		t.Errorf("cancelling replaced the file: %q", got)
	}

	// Skip existing leaves it, Overwrite replaces it.
	a, mine = open(t)
	key(a, "F5")
	key(a, "Enter")
	key(a, "Right") // Skip existing
	key(a, "Enter")
	if got := read(t, mine); got != "MY OWN FILE" {
		t.Errorf("Skip existing replaced the file: %q", got)
	}
	a, mine = open(t)
	key(a, "F5")
	key(a, "Enter")
	key(a, "Enter") // Overwrite
	if got := read(t, mine); got != "hello from the archive" {
		t.Errorf("Overwrite left %q", got)
	}
	assertNoPartFiles(t, filepath.Dir(mine))

	// A whole directory with nothing in the way needs no question.
	a, _ = open(t)
	a.tab().SetCursorOn("docs")
	key(a, "F5")
	key(a, "Enter")
	if len(a.dialogs) != 0 {
		t.Fatalf("nothing clashes, so nothing should be asked: %T", a.top())
	}
	if got := read(t, filepath.Join(a.other().Path, "docs", "deep", "x.txt")); got != "deep" {
		t.Errorf("the directory was not extracted: %q", got)
	}
}

// A file that is not UTF-8 is edited as Windows-1252 and written back the
// same way: the bytes nobody touched stay exactly as they were.
func TestEditorKeepsWindows1252(t *testing.T) {
	a, data := testApp(t)
	p := filepath.Join(data, "latin1.txt")
	var orig []byte
	for b := 1; b < 256; b++ { // every byte but NUL, which marks a binary file
		if b == '\r' {
			continue // a lone CR is a line ending of its own kind
		}
		orig = append(orig, byte(b))
	}
	orig = append(orig, []byte("\ncaf\xe9 cr\xe8me\n")...)
	os.WriteFile(p, orig, 0o644)
	e, err := newEditor(p, 4)
	if err != nil {
		t.Fatal(err)
	}
	if !e.cp1252 {
		t.Fatal("the file should have been recognised as not UTF-8")
	}
	if got := string(e.lines[len(e.lines)-1]); got != "café crème" {
		t.Errorf("the text reads %q", got)
	}
	if !e.save(a, p) {
		t.Fatalf("saving failed: %s", a.status)
	}
	if got, _ := os.ReadFile(p); string(got) != string(orig) {
		t.Fatalf("an untouched save changed the file:\n was %q\n now %q", orig, got)
	}

	// Typing something the encoding has (é, €) keeps it Windows-1252.
	e.row, e.col = len(e.lines)-1, 0
	e.insert("é€ ", true)
	if !e.save(a, p) {
		t.Fatalf("saving failed: %s", a.status)
	}
	got, _ := os.ReadFile(p)
	if !strings.HasSuffix(string(got), "\xe9\x80 caf\xe9 cr\xe8me\n") {
		t.Errorf("the edit was not written as Windows-1252: %q", got[len(got)-20:])
	}

	// Something it cannot hold is not silently replaced: the editor asks.
	e.insert("→", true)
	a.push(e)
	if e.save(a, p) {
		t.Fatal("saving should not go through without asking")
	}
	if _, ok := a.top().(*ConfirmDialog); !ok {
		t.Fatalf("expected a question, got %T", a.top())
	}
	key(a, "Right") // Save as UTF-8
	key(a, "Enter")
	got, _ = os.ReadFile(p)
	if !strings.Contains(string(got), "→") || !strings.Contains(string(got), "café crème") {
		t.Errorf("after saving as UTF-8 the file ends %q", got[len(got)-30:])
	}

	// A UTF-8 file is still just that.
	u := filepath.Join(data, "utf8.txt")
	os.WriteFile(u, []byte("grüße → ok\n"), 0o644)
	e2, _ := newEditor(u, 4)
	if e2.cp1252 {
		t.Error("a UTF-8 file was taken for Windows-1252")
	}
}

// Pasting text with Windows line ends must not leave carriage returns in
// the lines.
func TestEditorPasteNormalisesLineEnds(t *testing.T) {
	a, data := testApp(t)
	p := filepath.Join(data, "p.txt")
	os.WriteFile(p, []byte("x\n"), 0o644)
	a.readClip = func() (string, bool) { return "one\r\ntwo\rthree", true }
	e, _ := newEditor(p, 4)
	a.push(e)
	key(a, "Ctrl+V")
	var lines []string
	for _, l := range e.lines {
		lines = append(lines, string(l))
	}
	if got := strings.Join(lines, "|"); got != "one|two|threex" {
		t.Errorf("after the paste the lines are %q", got)
	}
}

// Searching goes on from the cursor, which after a match stands at its
// end: a match that starts right there must not be skipped.
func TestEditorFindsAdjacentMatches(t *testing.T) {
	a, data := testApp(t)
	p := filepath.Join(data, "r.txt")
	os.WriteFile(p, []byte("a,,b,,,c\n"), 0o644)
	e, _ := newEditor(p, 4)
	e.search, e.replace = ",", ";"
	if e.find(a, false) {
		e.replaceLoop(a, true)
	}
	if got := string(e.lines[0]); got != "a;;b;;;c" {
		t.Errorf("Replace All gave %q, want a;;b;;;c", got)
	}

	// Replacing by something that contains the search text does not loop.
	os.WriteFile(p, []byte("a a a\n"), 0o644)
	e, _ = newEditor(p, 4)
	e.search, e.replace = "a", "aa"
	if e.find(a, false) {
		e.replaceLoop(a, true)
	}
	if got := string(e.lines[0]); got != "aa aa aa" {
		t.Errorf("replacing a by aa gave %q", got)
	}

	// Find next, then find previous, walk the matches both ways.
	os.WriteFile(p, []byte("xaaaa\n"), 0o644)
	e, _ = newEditor(p, 4)
	e.search = "aa"
	var cols []int
	for i := 0; i < 2; i++ {
		e.find(a, false)
		cols = append(cols, e.anchor[1])
	}
	if cols[0] != 1 || cols[1] != 3 {
		t.Errorf("find next found matches at %v, want [1 3]", cols)
	}
	e.find(a, true)
	if e.anchor[1] != 1 {
		t.Errorf("find previous stayed at column %d, want 1", e.anchor[1])
	}
}

// A result that arrives while another box is open over the search dialog
// still reaches it.
func TestSearchResultReachesTheDialogUnderAMenu(t *testing.T) {
	a, _ := testApp(t)
	a.index.Configure(a.cfg, nil)
	a.index.Build()
	key(a, "Ctrl+F")
	d := a.top().(*SearchDialog)
	d.edit.Set("x")
	d.busy, d.gen = true, 7
	a.push(&ConfirmDialog{Title: "a box on top", Buttons: []string{"OK"}})
	a.handleEvent(&EventSearchResult{gen: 7, query: "x", results: []string{"r"}, total: 1})
	a.pop()
	if d.busy || len(d.results) != 1 {
		t.Errorf("the result was lost: busy=%v results=%d", d.busy, len(d.results))
	}
}

// A character cut in two by a pipe read is put together again.
func TestConsoleJoinsACharacterSplitAcrossReads(t *testing.T) {
	c := newConsole(tcell.StyleDefault, 100)
	b := []byte("grüße → ok\n")
	for i := range b { // one byte at a time: every possible cut
		c.Feed(b[i : i+1])
	}
	if got := c.Text(); got != "grüße → ok\n" {
		t.Errorf("fed byte by byte the console holds %q", got)
	}
	// Bytes that are not UTF-8 at all still come out as something.
	c = newConsole(tcell.StyleDefault, 100)
	c.Feed([]byte("a\xe4b\n"))
	if got := c.Text(); !strings.HasPrefix(got, "a") || !strings.HasSuffix(got, "b\n") {
		t.Errorf("invalid input gave %q", got)
	}
}

// Inside an archive the tab's path is a file. A new tab opens the
// directory the archive is in, and nothing tries to create files "in" it.
func TestNewTabAndEditingInsideAnArchive(t *testing.T) {
	a, data, _ := zipApp(t)
	a.tab().SetCursorOn("bundle.zip")
	key(a, "Enter")
	key(a, "Ctrl+Shift+T")
	nt := a.tab()
	if nt.Err != nil || a.statusErr {
		t.Fatalf("the new tab shows an error: %v / %q", nt.Err, a.status)
	}
	if nt.Path != data || nt.Zip != nil {
		t.Errorf("the new tab is at %s (zip=%v), want %s", nt.Path, nt.Zip != nil, data)
	}
	if cur := nt.Current(); cur == nil || cur.Name != "bundle.zip" {
		t.Errorf("the cursor should be on the archive, it is on %v", cur)
	}
	key(a, "Ctrl+PgUp") // back to the tab inside the archive
	if a.tab().Zip == nil {
		t.Fatal("expected to be back inside the archive")
	}
	if got := a.tab().diskDir(); got != data {
		t.Errorf("commands would run in %s, want %s", got, data)
	}
	key(a, "Shift+F4")
	if len(a.dialogs) != 0 || !a.statusErr {
		t.Errorf("creating a file inside an archive should be refused (status %q)", a.status)
	}
}

// Every key bound to new_tab works where a result can be opened in a tab,
// not only the first one listed.
func TestEveryNewTabKeyWorksInTheSearchDialog(t *testing.T) {
	a, _ := testApp(t)
	a.cfg.Keys["new_tab"] = []string{"Ctrl+Shift+T", "F12"}
	a.keymap = buildKeymap(a.cfg)
	a.index.Configure(a.cfg, nil)
	a.index.Build()
	key(a, "Ctrl+F")
	typeText(a, "deep")
	waitSearch(t, a)
	tabs := len(a.panel().Tabs)
	key(a, "F12")
	if len(a.panel().Tabs) != tabs+1 {
		t.Errorf("the second key bound to new_tab did not open a tab")
	}
}

// Removing many directories at once must not take time proportional to
// (directories in the index) x (directories removed).
func TestIndexDropsRemovedTreesQuickly(t *testing.T) {
	ix := newIndex()
	sep := string(filepath.Separator)
	root := sep + "root"
	var blob nameBlob
	for i := 0; i < 2000; i++ {
		n := fmt.Sprintf("t%04d", i)
		blob = blob.add(n)
		ix.dirs[filepath.Join(root, n)] = blobOf("inside.txt")
		ix.dirs[filepath.Join(root, n, "sub")] = blobOf("deep.txt")
		ix.count += 3
	}
	blob = blob.add("stays")
	ix.dirs[root] = blob
	ix.dirs[filepath.Join(root, "stays")] = blobOf("kept.txt")
	ix.count += 2
	for i := 0; i < 200000; i++ {
		ix.dirs[filepath.Join(sep+"other", fmt.Sprintf("d%06d", i))] = nil
	}
	var batch []fsEvent
	for i := 0; i < 2000; i++ {
		batch = append(batch, fsEvent{fsRemove, filepath.Join(root, fmt.Sprintf("t%04d", i))})
	}
	start := time.Now()
	ix.apply(batch)
	if el := time.Since(start); el > 2*time.Second {
		t.Errorf("removing 2,000 directories took %s", el.Round(time.Millisecond))
	}
	if _, ok := ix.dirs[filepath.Join(root, "t0000", "sub")]; ok {
		t.Error("a subdirectory of a removed directory is still indexed")
	}
	if _, ok := ix.dirs[filepath.Join(root, "stays")]; !ok {
		t.Error("an unrelated directory was dropped")
	}
	if len(ix.dirs) != 200000+2 {
		t.Errorf("%d directories left, want %d", len(ix.dirs), 200000+2)
	}
	if ix.count != 2 {
		t.Errorf("count = %d, want 2 (stays and kept.txt)", ix.count)
	}
}

// Saving through the editor replaces the file in one step and leaves no
// temporary file; "Save as" onto another file asks first.
func TestEditorSavesSafely(t *testing.T) {
	a, data := testApp(t)
	p := filepath.Join(data, "s.txt")
	os.WriteFile(p, []byte("before\n"), 0o644)
	if err := writeFileSafely(p, []byte("after\n")); err != nil {
		t.Fatal(err)
	}
	if got := read(t, p); got != "after\n" {
		t.Errorf("the file holds %q", got)
	}
	assertNoPartFiles(t, data)

	e, _ := newEditor(p, 4)
	a.push(e)
	key(a, "Shift+F2")
	a.top().(*InputDialog).Edit.Set("file2.txt") // exists, someone else's
	key(a, "Enter")
	if _, ok := a.top().(*ConfirmDialog); !ok {
		t.Fatalf("Save as onto an existing file should ask, got %T", a.top())
	}
	key(a, "Enter") // Cancel is the default
	if got := read(t, filepath.Join(data, "file2.txt")); got != "hello file2.txt" {
		t.Errorf("the other file was overwritten: %q", got)
	}
	key(a, "Shift+F2")
	a.top().(*InputDialog).Edit.Set("brand-new.txt")
	key(a, "Enter")
	if got := read(t, filepath.Join(data, "brand-new.txt")); got != "after\n" {
		t.Errorf("Save as to a free name wrote %q", got)
	}
}

// A transfer into a directory that is not on screen forgets that
// directory's cached listing, so it is not shown stale afterwards.
func TestTransferDropsCachedListings(t *testing.T) {
	a, data := testApp(t)
	a.dirs = newDirCache(time.Hour, func(string) bool { return true })
	elsewhere := filepath.Join(filepath.Dir(data), "elsewhere")
	os.MkdirAll(elsewhere, 0o755)
	a.dirs.put(elsewhere, nil, nil)
	if _, ok := a.dirs.get(elsewhere); !ok {
		t.Fatal("the listing should be cached to begin with")
	}
	a.tab().SetCursorOn("file1.txt")
	a.doCopyOrMove(a.tab(), a.tab().Targets(), elsewhere, false, copyOptions{Background: true})
	waitTransfers(t, a)
	if _, ok := a.dirs.get(elsewhere); ok {
		t.Error("the cached listing survived a copy into the directory")
	}
}
