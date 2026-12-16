package main

// Regression tests for the file-operation findings of the review of
// 2026-12-02.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func quiet(string, int64, int64) bool { return true }

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// findTab puts the active tab into search-results mode for mask.
func findTab(t *testing.T, a *App, mask string) *Tab {
	t.Helper()
	key(a, "Alt+F7")
	d, ok := a.top().(*FindDialog)
	if !ok {
		t.Fatalf("expected the Find file dialog, got %T", a.top())
	}
	d.masks.Set(mask)
	key(a, "Enter")
	if a.tab().Find == nil {
		t.Fatal("no search results")
	}
	return a.tab()
}

// A notes file that cannot be understood is left alone by a rename; it
// used to be read as "no notes" and then deleted as empty.
func TestRenameLeavesUnreadableNotesAlone(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.txt"), "x")
	broken := "{\n  \"keep.txt\": \"important\",\n}\n" // a trailing comma
	mustWrite(t, filepath.Join(dir, ".near-notes"), broken)
	if err := renameMany(dir, []renamePair{{Old: "a.txt", New: "b.txt"}}, ".near-notes"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, ".near-notes")); err != nil || string(got) != broken {
		t.Fatalf("notes file: %q, %v", got, err)
	}
	// Neither do the other writers touch it.
	deleteNote(dir, "keep.txt", ".near-notes")
	moveNote(dir, "keep.txt", t.TempDir(), "k", ".near-notes")
	if got, _ := os.ReadFile(filepath.Join(dir, ".near-notes")); string(got) != broken {
		t.Fatalf("notes file was rewritten: %q", got)
	}
}

// Notes follow a swap and a chain of names.
func TestNotesFollowASwap(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a", "b", "c"} {
		mustWrite(t, filepath.Join(dir, n), n)
	}
	if err := saveNotes(dir, ".near-notes", map[string]string{"a": "note A", "b": "note B", "c": "note C"}); err != nil {
		t.Fatal(err)
	}
	if err := renameMany(dir, []renamePair{{Old: "a", New: "b"}, {Old: "b", New: "a"}}, ".near-notes"); err != nil {
		t.Fatal(err)
	}
	got := loadNotes(dir, ".near-notes")
	if got["a"] != "note B" || got["b"] != "note A" || got["c"] != "note C" {
		t.Fatalf("after the swap: %v", got)
	}
	if err := renameMany(dir, []renamePair{{Old: "a", New: "b"}, {Old: "b", New: "d"}}, ".near-notes"); err != nil {
		t.Fatal(err)
	}
	got = loadNotes(dir, ".near-notes")
	if got["b"] != "note B" || got["d"] != "note A" || len(got) != 3 {
		t.Fatalf("after the chain: %v", got)
	}
}

// "Only newer" leaves a file behind two levels down; the directories above
// it stay with it and the move is not an error.
func TestOnlyNewerMoveOfNestedDirectories(t *testing.T) {
	a, data := testApp(t)
	src, dst := filepath.Join(data, "s", "d"), filepath.Join(data, "t", "d")
	mustWrite(t, filepath.Join(src, "sub", "deep", "old"), "old")
	mustWrite(t, filepath.Join(src, "sub", "deep", "new"), "new")
	mustWrite(t, filepath.Join(src, "top"), "top")
	mustWrite(t, filepath.Join(dst, "sub", "deep", "old"), "newer")
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(src, "sub", "deep", "old"), past, past); err != nil {
		t.Fatal(err)
	}
	if err := moveTree(src, dst, copyFlags{OnlyNewer: true}, quiet); !errors.Is(err, errStayed) {
		t.Fatalf("moveTree: %v, want errStayed", err)
	}
	if got, _ := os.ReadFile(filepath.Join(src, "sub", "deep", "old")); string(got) != "old" {
		t.Fatalf("the file that is not newer should have stayed: %q", got)
	}
	for _, moved := range []string{filepath.Join("sub", "deep", "new"), "top"} {
		if _, err := os.Stat(filepath.Join(dst, moved)); err != nil {
			t.Fatalf("%s was not moved: %v", moved, err)
		}
		if _, err := os.Stat(filepath.Join(src, moved)); err == nil {
			t.Fatalf("%s is still in the source", moved)
		}
	}
	// Through the queue it is a finished transfer, not a failed one, and
	// the entries after it are still done.
	mustWrite(t, filepath.Join(data, "s", "d", "sub", "deep", "again"), "x")
	mustWrite(t, filepath.Join(data, "s", "after.txt"), "after")
	tab := a.tab()
	tab.Path = filepath.Join(data, "s")
	a.doCopyOrMove(tab, []Entry{{Name: "d", IsDir: true}, {Name: "after.txt"}}, filepath.Join(data, "t"), true,
		copyOptions{Policy: "Only newer", Background: true})
	if !a.transfers.waitIdle(5 * time.Second) {
		t.Fatal("transfer did not finish")
	}
	if _, err := os.Stat(filepath.Join(data, "t", "after.txt")); err != nil {
		t.Fatalf("the entry after the half-moved directory was not moved: %v", err)
	}
}

// F6 to the same name in another case is a rename, also where the file
// system does not tell the two names apart.
func TestMoveToTheSameNameInAnotherCase(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "foo.txt"), "x")
	if err := moveTree(filepath.Join(dir, "foo.txt"), filepath.Join(dir, "FOO.TXT"), copyFlags{}, quiet); err != nil {
		t.Fatal(err)
	}
	des, _ := os.ReadDir(dir)
	if len(des) != 1 || des[0].Name() != "FOO.TXT" {
		t.Fatalf("directory now holds %v", des)
	}
}

// Search results that share a name cannot go to one directory together.
func TestSameNamedResultsAreNotWrittenOverEachOther(t *testing.T) {
	a, data := testApp(t)
	mustWrite(t, filepath.Join(data, "x", "a.txt"), "from x")
	mustWrite(t, filepath.Join(data, "y", "a.txt"), "from y")
	out := filepath.Join(data, "out")
	if err := os.Mkdir(out, 0o755); err != nil {
		t.Fatal(err)
	}
	targets := []Entry{{Name: filepath.Join("x", "a.txt")}, {Name: filepath.Join("y", "a.txt")}}
	for _, policy := range []string{"Ask", "Overwrite", "Skip"} {
		a.doCopyOrMove(a.tab(), targets, out, true, copyOptions{Policy: policy, Background: true})
		a.transfers.waitIdle(5 * time.Second)
		if !a.statusErr || !strings.Contains(a.status, "would both become a.txt") {
			t.Fatalf("%s: status %q", policy, a.status)
		}
		for _, d := range []string{"x", "y"} {
			if got, _ := os.ReadFile(filepath.Join(data, d, "a.txt")); string(got) != "from "+d {
				t.Fatalf("%s: %s/a.txt is %q", policy, d, got)
			}
		}
		if _, err := os.Stat(filepath.Join(out, "a.txt")); err == nil {
			t.Fatalf("%s: something was written", policy)
		}
	}
}

// Mass rename is refused on search results, whose names are paths.
func TestMassRenameIsRefusedOnSearchResults(t *testing.T) {
	a, data := testApp(t)
	tab := findTab(t, a, "*.md")
	tab.SetCursorOn(filepath.Join("gamma", "inner", "deep.md"))
	key(a, "Ctrl+F6")
	if len(a.dialogs) != 0 {
		t.Fatalf("a dialog opened on search results: %T", a.top())
	}
	if !a.statusErr {
		t.Fatalf("no explanation: %q", a.status)
	}
	if _, err := os.Stat(filepath.Join(data, "gamma", "inner", "deep.md")); err != nil {
		t.Fatal(err)
	}
}

// A note written on a search result belongs to the result's directory.
func TestNoteOnASearchResult(t *testing.T) {
	a, data := testApp(t)
	tab := findTab(t, a, "*.md")
	tab.SetCursorOn(filepath.Join("gamma", "inner", "deep.md"))
	a.editNote()
	if _, ok := a.top().(*TextDialog); !ok {
		t.Fatalf("expected the note box, got %T", a.top())
	}
	typeText(a, "found it")
	key(a, "F2")
	if len(a.dialogs) != 0 {
		key(a, "Ctrl+Enter")
	}
	inner := filepath.Join(data, "gamma", "inner")
	if got := loadNotes(inner, a.cfg.NotesFile); got["deep.md"] != "found it" {
		t.Fatalf("notes of the result's directory: %v (status %q)", got, a.status)
	}
	if _, err := os.Stat(filepath.Join(data, a.cfg.NotesFile)); err == nil {
		t.Fatal("a notes file was written where the search started")
	}
}

// Replacing something by a link keeps it until the link exists, and never
// clears a directory for it.
func TestCopyingALinkOverSomething(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "target"), "t")
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "target"), link); err != nil {
		t.Skip("cannot make symbolic links here:", err)
	}
	mustWrite(t, filepath.Join(dir, "tree", "keep"), "keep")
	li, _ := os.Lstat(link)
	if err := copyNode(link, filepath.Join(dir, "tree"), li, copyFlags{Overwrite: true}, quiet); err == nil {
		t.Fatal("a link replaced a directory")
	}
	if _, err := os.Stat(filepath.Join(dir, "tree", "keep")); err != nil {
		t.Fatal("the directory was cleared:", err)
	}
	mustWrite(t, filepath.Join(dir, "file"), "old")
	if err := copyNode(link, filepath.Join(dir, "file"), li, copyFlags{Overwrite: true}, quiet); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(filepath.Join(dir, "file")); fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the file was not replaced by the link")
	}
	// A link moved onto what it points to is refused; the file stays.
	if err := moveTree(link, filepath.Join(dir, "target"), copyFlags{Overwrite: true}, quiet); err == nil {
		t.Fatal("a link was moved onto its own target")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "target")); string(got) != "t" {
		t.Fatalf("target is now %q", got)
	}
	des, _ := os.ReadDir(dir)
	for _, de := range des {
		if strings.HasPrefix(de.Name(), copyPartPrefix) {
			t.Fatalf("left behind: %s", de.Name())
		}
	}
}

// Renaming over a file without the Recycle Bin replaces it in one step:
// when the rename cannot happen, the file in the way is still there.
func TestRenameOverKeepsTheFileWhenTheRenameFails(t *testing.T) {
	a, data := testApp(t)
	a.cfg.DeleteToTrash = false
	a.renameOver(a.tab(), data, "no-such-file.txt", "file1.txt")
	if got, _ := os.ReadFile(filepath.Join(data, "file1.txt")); string(got) != "hello file1.txt" {
		t.Fatalf("file1.txt is %q", got)
	}
	if !a.statusErr {
		t.Fatal("no error reported")
	}
	// And when it can, the notes follow.
	if err := saveNotes(data, a.cfg.NotesFile, map[string]string{"file2.txt": "two", "file1.txt": "one"}); err != nil {
		t.Fatal(err)
	}
	a.renameOver(a.tab(), data, "file2.txt", "file1.txt")
	if got, _ := os.ReadFile(filepath.Join(data, "file1.txt")); string(got) != "hello file2.txt" {
		t.Fatalf("file1.txt is %q", got)
	}
	if got := loadNotes(data, a.cfg.NotesFile); got["file1.txt"] != "two" || len(got) != 1 {
		t.Fatalf("notes: %v", got)
	}
}

func TestIsSubPath(t *testing.T) {
	sep := string(filepath.Separator)
	root := t.TempDir()
	for _, c := range []struct {
		parent, child string
		want          bool
	}{
		{root + sep + "a", root + sep + "a", true},
		{root + sep + "a", root + sep + "a" + sep + "b", true},
		{root + sep + "a", root + sep + "a" + sep + "..foo", true},
		{root + sep + "a", root + sep + "b", false},
		{root + sep + "a", root, false},
	} {
		if got := isSubPath(c.parent, c.child); got != c.want {
			t.Errorf("isSubPath(%q, %q) = %v", c.parent, c.child, got)
		}
	}
}

// Where there is no Recycle Bin a delete is a permanent one and says so,
// even with confirmations switched off.
func TestDeleteWithoutARecycleBinAsks(t *testing.T) {
	a, data := testApp(t)
	old := trashAvailable
	trashAvailable = func(string) bool { return false }
	defer func() { trashAvailable = old }()
	a.cfg.DeleteToTrash, a.cfg.ConfirmDelete = true, false
	a.tab().SetCursorOn("file1.txt")
	key(a, "F8")
	if _, ok := a.top().(*ConfirmDialog); !ok {
		t.Fatalf("no question was asked; status %q", a.status)
	}
	txt := screenText(a)
	if !strings.Contains(txt, "permanently") || !strings.Contains(txt, "There is no "+trashName+" here") {
		t.Fatalf("the box does not say what will happen:\n%s", txt)
	}
	if _, err := os.Stat(filepath.Join(data, "file1.txt")); err != nil {
		t.Fatal("deleted before the answer")
	}
	key(a, "Enter")
	if _, err := os.Stat(filepath.Join(data, "file1.txt")); err == nil {
		t.Fatal("not deleted")
	}
	if strings.Contains(a.status, trashName) {
		t.Fatalf("status claims the %s: %q", trashName, a.status)
	}
}

// A notes file that says null is no notes, not a nil map every writer
// panics on.
func TestNotesFileHoldingNull(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".near-notes"), []byte("null"), 0o644); err != nil {
		t.Fatal(err)
	}
	notes, err := readNotes(dir, ".near-notes")
	if err != nil || notes == nil {
		t.Fatalf("readNotes = %v, %v", notes, err)
	}
	notes["x"] = "y" // what the writers do
}
