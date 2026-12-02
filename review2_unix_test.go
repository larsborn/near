//go:build !windows

package main

// Regression tests for the findings of both reviews that cannot happen on
// Windows.

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A named pipe is neither copied nor searched: opening one waits for a
// writer for ever.
func TestPipesAreNotRead(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Skip("cannot make a named pipe here:", err)
	}
	done := make(chan error, 1)
	go func() { done <- copyTree(fifo, filepath.Join(dir, "copy"), copyFlags{}, quiet) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "pipe") {
			t.Fatalf("copying a pipe: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("copying a pipe hangs")
	}
	m, err := newFindMatcher(findSpec{Masks: "*", Text: "needle"}, ".near-notes")
	if err != nil {
		t.Fatal(err)
	}
	found := make(chan bool, 1)
	go func() { found <- m.contains(fifo) }()
	select {
	case got := <-found:
		if got {
			t.Fatal("text found in a pipe")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("searching a pipe hangs")
	}
}

// Renaming to a name that differs only in case, where that is another
// file, is a clash and not "the same entry".
func TestRenameToAnotherFilesNameInOtherCase(t *testing.T) {
	a, data := testApp(t)
	mustWrite(t, filepath.Join(data, "report.txt"), "mine")
	mustWrite(t, filepath.Join(data, "REPORT.txt"), "theirs")
	if sameEntry(filepath.Join(data, "report.txt"), filepath.Join(data, "REPORT.txt")) {
		t.Skip("this file system does not tell the two names apart")
	}
	a.reloadAll()
	a.tab().SetCursorOn("report.txt")
	a.renameCurrent()
	d, ok := a.top().(*InputDialog)
	if !ok {
		t.Fatalf("expected the rename box, got %T", a.top())
	}
	d.Edit.Set("REPORT.txt")
	key(a, "Enter")
	if _, asking := a.top().(*ConfirmDialog); !asking {
		t.Fatal("no question about the name that is taken")
	}
	key(a, "Enter") // OK: nothing is renamed
	for name, want := range map[string]string{"report.txt": "mine", "REPORT.txt": "theirs"} {
		if got, _ := os.ReadFile(filepath.Join(data, name)); string(got) != want {
			t.Fatalf("%s is %q", name, got)
		}
	}
	des, _ := os.ReadDir(data)
	for _, de := range des {
		if strings.Contains(de.Name(), "near-tmp") {
			t.Fatalf("left under a temporary name: %s", de.Name())
		}
	}
}

// A .trashinfo record keeps the slashes of the path it names.
func TestTrashInfoPath(t *testing.T) {
	if got, want := trashInfoPath("/home/a b/grüße/x.txt"), "/home/a%20b/gr%C3%BC%C3%9Fe/x.txt"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if got, want := trashInfoPath("sub dir/x"), "sub%20dir/x"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

// A copy gets the mode a newly created file gets: the source's, less what
// the umask takes away.
func TestCopyHonoursTheUmask(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	mustWrite(t, src, "x")
	if err := os.Chmod(src, 0o666); err != nil {
		t.Fatal(err)
	}
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	if err := copyTree(src, filepath.Join(dir, "dst"), copyFlags{}, quiet); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, "dst"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o644 {
		t.Fatalf("the copy has mode %o, want 644", st.Mode().Perm())
	}
}

// Find file does not go round a link that leads back up.
func TestFindDoesNotFollowALinkToItsOwnParent(t *testing.T) {
	a, data := testApp(t)
	if err := os.Symlink(data, filepath.Join(data, "gamma", "up")); err != nil {
		t.Skip("cannot make symbolic links here:", err)
	}
	tab := findTab(t, a, "deep.md")
	n := 0
	for _, e := range tab.Entries {
		if strings.HasSuffix(e.Name, "deep.md") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("deep.md was found %d times: %v", n, names(tab))
	}
}
