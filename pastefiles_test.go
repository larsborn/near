package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeClipFiles makes the App see files on the clipboard, and records
// whether the clipboard was emptied.
func fakeClipFiles(a *App, cf clipFiles) *bool {
	emptied := new(bool)
	a.readClipFiles = func() (clipFiles, bool) { return cf, len(cf.paths) > 0 }
	a.emptyClip = func(seq uintptr) {
		if seq == cf.seq {
			*emptied = true
		}
	}
	return emptied
}

// Files copied in Explorer are copied into the active panel by Ctrl+V,
// from wherever they are; the clipboard keeps them.
func TestCtrlVPastesCopiedFiles(t *testing.T) {
	a, data := testApp(t)
	elsewhere := t.TempDir()
	one, two := filepath.Join(elsewhere, "one.txt"), filepath.Join(data, "alpha", "two.txt")
	os.WriteFile(one, []byte("1"), 0o644)
	os.WriteFile(two, []byte("2"), 0o644)
	emptied := fakeClipFiles(a, clipFiles{paths: []string{one, two}, seq: 7})
	a.navigate(a.tab(), filepath.Join(data, "beta"), "")

	key(a, "Ctrl+V")
	waitTransfers(t, a)

	for _, f := range []string{one, two} {
		if _, err := os.Stat(filepath.Join(data, "beta", filepath.Base(f))); err != nil {
			t.Errorf("%s was not pasted: %v", filepath.Base(f), err)
		}
		if _, err := os.Stat(f); err != nil {
			t.Errorf("a copy took %s away: %v", f, err)
		}
	}
	if a.cmd.String() != "" {
		t.Errorf("files on the clipboard went to the command line as %q", a.cmd.String())
	}
	if *emptied {
		t.Error("a copy should leave the clipboard alone")
	}
	if !hasEntry(a.tab(), "one.txt") {
		t.Error("the panel was not reloaded")
	}
}

// Files cut in Explorer are moved, and the clipboard is emptied after.
func TestCtrlVMovesCutFiles(t *testing.T) {
	a, data := testApp(t)
	elsewhere := t.TempDir()
	cut := filepath.Join(elsewhere, "cut.txt")
	os.WriteFile(cut, []byte("x"), 0o644)
	emptied := fakeClipFiles(a, clipFiles{paths: []string{cut}, move: true, seq: 3})

	key(a, "Shift+Insert")
	waitTransfers(t, a)

	if _, err := os.Stat(filepath.Join(data, "cut.txt")); err != nil {
		t.Fatalf("the cut file did not arrive: %v", err)
	}
	if _, err := os.Stat(cut); !os.IsNotExist(err) {
		t.Errorf("the cut file is still where it was: %v", err)
	}
	if !*emptied {
		t.Error("the clipboard should be emptied after a cut was pasted")
	}
}

// A pasted file that exists asks first, like F5; Cancel does nothing and
// leaves the clipboard of a cut alone.
func TestPastedFileThatExistsAsks(t *testing.T) {
	a, data := testApp(t)
	elsewhere := t.TempDir()
	src := filepath.Join(elsewhere, "file1.txt")
	os.WriteFile(src, []byte("new"), 0o644)
	emptied := fakeClipFiles(a, clipFiles{paths: []string{src}, move: true})

	key(a, "Ctrl+V")
	if _, ok := a.top().(*ConfirmDialog); !ok || !strings.Contains(screenText(a), "Destination exists") {
		t.Fatalf("expected the Destination exists box, got %T", a.top())
	}
	key(a, "Esc")
	waitTransfers(t, a)
	if b, _ := os.ReadFile(filepath.Join(data, "file1.txt")); string(b) != "hello file1.txt" {
		t.Errorf("the existing file was changed: %q", b)
	}
	if _, err := os.Stat(src); err != nil || *emptied {
		t.Errorf("a cancelled paste moved something or emptied the clipboard: %v, %v", err, *emptied)
	}
}

// Copying a file into the directory it is in would be a copy onto itself;
// it is refused before anything runs.
func TestPasteIntoItsOwnDirectory(t *testing.T) {
	a, data := testApp(t)
	fakeClipFiles(a, clipFiles{paths: []string{filepath.Join(data, "file1.txt")}})
	key(a, "Ctrl+V")
	if len(a.dialogs) != 0 || a.transfers.active() || !a.statusErr || !strings.Contains(a.status, "already in this directory") {
		t.Fatalf("status %q (err %v), dialogs %d", a.status, a.statusErr, len(a.dialogs))
	}
	if b, _ := os.ReadFile(filepath.Join(data, "file1.txt")); string(b) != "hello file1.txt" {
		t.Errorf("file1.txt was changed: %q", b)
	}
}

// With text on the command line, or in the console view, Ctrl+V is still
// a text paste; and without files on the clipboard it is too.
func TestCtrlVPastesTextWhereFilesDoNotGo(t *testing.T) {
	a, data := testApp(t)
	src := filepath.Join(t.TempDir(), "x.txt")
	os.WriteFile(src, []byte("x"), 0o644)
	fakeClipFiles(a, clipFiles{paths: []string{src}})
	a.clipboard = "text"

	typeText(a, "echo ")
	key(a, "Ctrl+V")
	if a.cmd.String() != "echo text" || len(a.dialogs) != 0 {
		t.Fatalf("typing + Ctrl+V: %q, dialogs %d", a.cmd.String(), len(a.dialogs))
	}
	a.cmd.Set("")
	a.hideAll = true
	key(a, "Ctrl+V")
	if a.cmd.String() != "text" || len(a.dialogs) != 0 {
		t.Fatalf("console view + Ctrl+V: %q, dialogs %d", a.cmd.String(), len(a.dialogs))
	}
	a.cmd.Set("")
	a.hideAll = false
	fakeClipFiles(a, clipFiles{})
	key(a, "Ctrl+V")
	if a.cmd.String() != "text" {
		t.Fatalf("no files on the clipboard + Ctrl+V: %q", a.cmd.String())
	}
	if _, err := os.Stat(filepath.Join(data, "x.txt")); !os.IsNotExist(err) {
		t.Errorf("x.txt was pasted: %v", err)
	}
}

// fakeClipWriter records what Ctrl+C / Ctrl+X put on the clipboard.
type fakeClipWriter struct {
	paths []string
	move  bool
	calls int
}

func (w *fakeClipWriter) write(paths []string, move bool) bool {
	w.paths, w.move = paths, move
	w.calls++
	return true
}

// Ctrl+C on an empty command line puts the selection on the clipboard as
// files, Ctrl+X does the same as a Cut; nothing is moved until a paste.
func TestCtrlCAndCtrlXPutFilesOnTheClipboard(t *testing.T) {
	a, data := testApp(t)
	w := &fakeClipWriter{}
	a.writeClipFiles = w.write
	a.tab().Selected = map[string]bool{"file1.txt": true, "alpha": true}

	key(a, "Ctrl+C")
	want := []string{filepath.Join(data, "alpha"), filepath.Join(data, "file1.txt")}
	if w.calls != 1 || w.move || strings.Join(w.paths, "|") != strings.Join(want, "|") {
		t.Fatalf("Ctrl+C put %q (move %v, %d calls), want %q", w.paths, w.move, w.calls, want)
	}
	if !strings.Contains(a.status, "2 entries copied") {
		t.Errorf("status %q", a.status)
	}

	a.tab().Selected = map[string]bool{}
	a.tab().SetCursorOn("photo.jpg")
	key(a, "Ctrl+X")
	if w.calls != 2 || !w.move || len(w.paths) != 1 || w.paths[0] != filepath.Join(data, "photo.jpg") {
		t.Fatalf("Ctrl+X put %q (move %v)", w.paths, w.move)
	}
	if !strings.Contains(a.status, "photo.jpg cut") {
		t.Errorf("status %q", a.status)
	}
	if _, err := os.Stat(filepath.Join(data, "photo.jpg")); err != nil {
		t.Errorf("a cut moved or removed the file before any paste: %v", err)
	}
}

// With text on the command line Ctrl+C copies that text and Ctrl+X steps
// the history; in the console view neither touches the panels.
func TestCtrlCAndCtrlXLeaveTypingAlone(t *testing.T) {
	a, _ := testApp(t)
	w := &fakeClipWriter{}
	a.writeClipFiles = w.write
	typeText(a, "echo hi")
	key(a, "Shift+Home")
	key(a, "Ctrl+C")
	if a.clipboard != "echo hi" {
		t.Errorf("Ctrl+C with text copied %q", a.clipboard)
	}
	a.history = []string{"older"}
	a.histPos = 0
	key(a, "Ctrl+X") // history_next from the only entry: back to an empty line
	if a.cmd.String() == "echo hi" {
		t.Errorf("Ctrl+X with text did not step the history")
	}
	a.cmd.Set("")
	a.hideAll = true
	key(a, "Ctrl+C")
	key(a, "Ctrl+X")
	if w.calls != 0 {
		t.Fatalf("files went to the clipboard %d times, want none", w.calls)
	}
}

// Files cut in NEAR are moved by Ctrl+V in NEAR too, wherever the panel is.
func TestCutInNearPasteInNear(t *testing.T) {
	a, data := testApp(t)
	var held clipFiles
	a.writeClipFiles = func(p []string, move bool) bool { held = clipFiles{paths: p, move: move}; return true }
	a.readClipFiles = func() (clipFiles, bool) { return held, len(held.paths) > 0 }
	a.emptyClip = func(uintptr) { held = clipFiles{} }
	a.tab().SetCursorOn("file2.txt")
	key(a, "Ctrl+X")
	a.navigate(a.tab(), filepath.Join(data, "beta"), "")
	key(a, "Ctrl+V")
	waitTransfers(t, a)
	if _, err := os.Stat(filepath.Join(data, "beta", "file2.txt")); err != nil {
		t.Fatalf("not moved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(data, "file2.txt")); !os.IsNotExist(err) {
		t.Errorf("still at the source: %v", err)
	}
	if len(held.paths) != 0 {
		t.Error("the clipboard was not emptied after the cut was pasted")
	}
}

func hasEntry(t *Tab, name string) bool {
	for _, e := range t.Entries {
		if e.Name == name {
			return true
		}
	}
	return false
}
