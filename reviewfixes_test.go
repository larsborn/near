package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A "$" in a name is part of the name. NEAR used to run every path through
// environment expansion, including the ones it had built itself from a
// listing, so such a directory could not be entered and a copy aimed at
// one landed somewhere else.
func TestDollarInAPathIsPartOfTheName(t *testing.T) {
	a, data := testApp(t)
	name := "cost$USD"
	if err := os.MkdirAll(filepath.Join(data, name), 0o755); err != nil {
		t.Fatal(err)
	}
	a.reloadAll()
	a.tab().SetCursorOn(name)
	key(a, "Enter")
	if want := filepath.Join(data, name); a.tab().Path != want {
		t.Fatalf("Enter went to %s, want %s (status %q)", a.tab().Path, want, a.status)
	}

	// As a copy destination: the other panel stands in such a directory,
	// and the dialog is filled in with its path.
	b, _ := testApp(t)
	dollar := filepath.Join(b.other().Path, "in$BOX")
	if err := os.MkdirAll(dollar, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := b.navigate(b.other(), dollar, ""); err != nil {
		t.Fatal(err)
	}
	b.tab().SetCursorOn("file1.txt")
	key(b, "F5")
	key(b, "Enter")
	waitTransfers(t, b)
	if _, err := os.Stat(filepath.Join(dollar, "file1.txt")); err != nil {
		t.Fatalf("the copy did not arrive in %s: %v", dollar, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dollar), "in")); err == nil {
		t.Error("a file called \"in\" appeared beside the destination")
	}
}

// What the user types is still expanded: "~", variables that are set, and
// nothing else. A reference to a variable that does not exist is left as
// it is rather than deleted.
func TestTypedPathsExpand(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	os.MkdirAll(home, 0o755)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("NEAR_TEST_DIR", filepath.Join(base, "from-env"))
	os.Unsetenv("NEAR_TEST_UNSET")

	cases := []struct{ typed, want string }{
		{"plain", filepath.Join(base, "plain")},
		{"~/made", filepath.Join(home, "made")},
		{"$NEAR_TEST_DIR/x", filepath.Join(base, "from-env", "x")},
		{"${NEAR_TEST_DIR}", filepath.Join(base, "from-env")},
		{"%NEAR_TEST_DIR%", filepath.Join(base, "from-env")},
		{"cost$NEAR_TEST_UNSET", filepath.Join(base, "cost$NEAR_TEST_UNSET")},
		{"price $5", filepath.Join(base, "price $5")},
	}
	for _, c := range cases {
		if got := userPath(base, c.typed); got != c.want {
			t.Errorf("userPath(%q) = %q, want %q", c.typed, got, c.want)
		}
	}
	// Something that exists as typed is meant literally, even if it reads
	// like a variable that is set.
	lit := filepath.Join(base, "$NEAR_TEST_DIR")
	os.MkdirAll(lit, 0o755)
	if got := userPath(base, "$NEAR_TEST_DIR"); got != lit {
		t.Errorf("an existing literal name was expanded: %q", got)
	}
	// absPath never expands.
	if got := absPath(filepath.Join(base, "a$NEAR_TEST_DIR")); got != filepath.Join(base, "a$NEAR_TEST_DIR") {
		t.Errorf("absPath expanded: %q", got)
	}
}

// F7 with "~/name" creates it in the home directory, not a directory
// literally called "~" in whatever directory NEAR was started from.
func TestMkdirExpandsTilde(t *testing.T) {
	a, _ := testApp(t)
	cwd := t.TempDir()
	t.Chdir(cwd)
	home := filepath.Join(cwd, "home")
	os.MkdirAll(home, 0o755)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	key(a, "F7")
	a.top().(*InputDialog).Edit.Set("~/made")
	key(a, "Enter")
	if _, err := os.Stat(filepath.Join(home, "made")); err != nil {
		t.Errorf("~/made was not created in the home directory: %v (status %q)", err, a.status)
	}
	if _, err := os.Stat(filepath.Join(cwd, "~")); err == nil {
		t.Error("a directory literally called ~ was created")
	}
}

// Giving up on an overwrite must leave the file that was there: the copy
// is written beside it and only takes its name when complete.
func TestCancelledOverwriteKeepsTheOldFile(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src.bin"), filepath.Join(root, "dst.bin")
	os.WriteFile(src, make([]byte, 100), 0o644)
	os.WriteFile(dst, []byte("the old but complete file"), 0o644)
	info, _ := os.Stat(src)
	err := copyFile(src, dst, info, false, func(string, int64, int64) bool { return false })
	if err != errCancelled {
		t.Fatalf("err = %v, want errCancelled", err)
	}
	got, rerr := os.ReadFile(dst)
	if rerr != nil || string(got) != "the old but complete file" {
		t.Fatalf("the old file is %q (%v)", got, rerr)
	}
	assertNoPartFiles(t, root)

	// And a copy that goes through replaces it, keeping the time when asked.
	when := time.Date(2021, 3, 4, 5, 6, 7, 0, time.Local)
	os.Chtimes(src, when, when)
	info, _ = os.Stat(src)
	if err := copyFile(src, dst, info, true, func(string, int64, int64) bool { return true }); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(dst)
	if st.Size() != 100 || !st.ModTime().Equal(when) {
		t.Errorf("after the copy: size %d, time %s", st.Size(), st.ModTime())
	}
	assertNoPartFiles(t, root)
}

func assertNoPartFiles(t *testing.T, dir string) {
	t.Helper()
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), copyPartPrefix) {
			t.Errorf("a partial copy was left behind: %s", e.Name())
		}
	}
}

// Moving a directory onto an existing one with Overwrite merges the two.
// It used to remove the destination first, and with it everything that
// existed only there.
func TestMoveOverwriteMergesDirectories(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "s", "d"), filepath.Join(root, "t", "d")
	os.MkdirAll(filepath.Join(src, "sub"), 0o755)
	os.MkdirAll(filepath.Join(dst, "sub"), 0o755)
	os.WriteFile(filepath.Join(src, "new.txt"), []byte("new"), 0o644)
	os.WriteFile(filepath.Join(src, "both.txt"), []byte("from source"), 0o644)
	os.WriteFile(filepath.Join(src, "sub", "deep.txt"), []byte("deep"), 0o644)
	os.WriteFile(filepath.Join(dst, "both.txt"), []byte("from dest"), 0o644)
	os.WriteFile(filepath.Join(dst, "only-in-dest.txt"), []byte("precious"), 0o644)
	os.WriteFile(filepath.Join(dst, "sub", "kept.txt"), []byte("kept"), 0o644)

	if err := moveTree(src, dst, copyFlags{Overwrite: true}, func(string, int64, int64) bool { return true }); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"new.txt":          "new",
		"both.txt":         "from source",
		"only-in-dest.txt": "precious",
		"sub/deep.txt":     "deep",
		"sub/kept.txt":     "kept",
	} {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Errorf("%s holds %q (%v), want %q", name, got, err, want)
		}
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("the source directory should be gone after the move: %v", err)
	}

	// A file and a directory never replace each other.
	file := filepath.Join(root, "plain.txt")
	os.WriteFile(file, []byte("x"), 0o644)
	if err := moveTree(file, dst, copyFlags{Overwrite: true}, func(string, int64, int64) bool { return true }); err == nil {
		t.Error("a file was allowed to replace a directory")
	}
	if _, err := os.Stat(filepath.Join(dst, "only-in-dest.txt")); err != nil {
		t.Error("the directory was damaged by the refused move")
	}
}

// A rename batch that cannot be carried out changes nothing: entries that
// were already moved aside get their names back.
func TestFailedRenameBatchIsUndone(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b"), 0o644)
	err := renameMany(dir, []renamePair{
		{Old: "a.txt", New: "x.txt"},
		{Old: "b.txt", New: "y.txt"},
		{Old: "missing.txt", New: "z.txt"},
	}, ".near-notes")
	if err == nil {
		t.Fatal("renaming a file that is not there should fail")
	}
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	if got := strings.Join(names, " "); got != "a.txt b.txt" {
		t.Fatalf("after the failed batch the directory holds %q, want the original names", got)
	}
}

// A long operation polls for Esc, and used to throw away everything else
// it found in the queue. A command that finished meanwhile then stayed
// "running" for ever.
func TestProgressKeepsEventsThatAreNotKeys(t *testing.T) {
	a, _ := testApp(t)
	a.draw()
	a.running = exec.Command("x")
	ev := &EventCommandDone{}
	ev.SetEventNow()
	a.screen.PostEvent(ev)
	a.screen.PostEvent(eventFor("x")) // a key typed blind, which is dropped
	time.Sleep(20 * time.Millisecond)

	// The operation runs inside the handling of some event, as it does for
	// real; when that is over the kept event is handled.
	if !a.progress("Deleting", "item", -1, -1) {
		t.Fatal("no Esc was pressed")
	}
	if a.running == nil {
		t.Fatal("the event was handled in the middle of the operation")
	}
	a.handleEvent(&EventTransfer{})
	if a.running != nil {
		t.Error("the command's end was lost: it is still running")
	}
	if a.cmd.String() != "" {
		t.Errorf("a key typed during the operation acted afterwards: %q", a.cmd.String())
	}

	// Esc is still seen.
	a.screen.PostEvent(eventFor("Esc"))
	time.Sleep(20 * time.Millisecond)
	a.lastProgress = time.Time{}
	if a.progress("Deleting", "other item", -1, -1) {
		t.Error("Esc should stop the operation")
	}
}

// The marked text is found relative to where the console starts, which is
// not column 0 when it fills the column of a hidden panel.
func TestConsoleSelectionInAColumn(t *testing.T) {
	a, _ := testApp(t)
	a.draw()
	a.console.Println("ABCDEFGHIJ", a.theme.Cmd)
	key(a, "Ctrl+P") // hides the right panel; the console takes its column
	a.draw()
	if a.conArea.x == 0 {
		t.Fatal("the console should not start at column 0 here")
	}
	x0, y := a.conArea.x, a.conRowTop
	a.sel = conSelection{active: true, ax: x0, ay: y, cx: x0 + 2, cy: y}
	if got := a.selectedConsoleText(); got != "ABC" {
		t.Errorf("marking the first three cells copied %q, want ABC", got)
	}
	a.sel = conSelection{active: true, ax: x0 + 3, ay: y, cx: x0 + 9, cy: y}
	if got := a.selectedConsoleText(); got != "DEFGHIJ" {
		t.Errorf("marking the rest copied %q, want DEFGHIJ", got)
	}
}
