package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Renaming onto a name that is taken asks rather than refusing quietly:
// the two names usually differ by a single letter, which is exactly when
// a one-line status message looks like nothing having happened. OK is the
// default, so Enter leaves both files alone.
func TestRenameOntoAnExistingNameAsks(t *testing.T) {
	a, data := testApp(t)
	a.cfg.DeleteToTrash = false
	a.tab().SetCursorOn("file1.txt")
	key(a, "Shift+F6")
	a.top().(*InputDialog).Edit.Set("file2.txt")
	key(a, "Enter")

	d, ok := a.top().(*ConfirmDialog)
	if !ok {
		t.Fatalf("expected a box explaining the clash, got %T", a.top())
	}
	if got := strings.Join(d.Buttons, "|"); got != "OK|Overwrite" {
		t.Fatalf("buttons are %q", got)
	}
	if d.Active != 0 {
		t.Errorf("the default button is %q, want OK", d.Buttons[d.Active])
	}
	screen := screenText(a)
	for _, want := range []string{
		"Name already taken",
		filepath.Join("001", "data", "file2.txt"),
		"existing",
		"new",
		"Overwrite deletes the entry in the way for good.",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("the box does not show %q:\n%s", want, screen)
		}
	}

	key(a, "Enter") // the default, OK
	if len(a.dialogs) != 0 {
		t.Errorf("OK should close the box, %d left", len(a.dialogs))
	}
	for name, want := range map[string]string{"file1.txt": "hello file1.txt", "file2.txt": "hello file2.txt"} {
		got, err := os.ReadFile(filepath.Join(data, name))
		if err != nil || string(got) != want {
			t.Errorf("%s holds %q (%v), want %q", name, got, err, want)
		}
	}
}

// Overwrite goes through with it: the entry in the way is removed and the
// rename happens.
func TestRenameOverwrite(t *testing.T) {
	a, data := testApp(t)
	a.cfg.DeleteToTrash = false // the test must not fill the real Recycle Bin
	a.tab().SetCursorOn("file1.txt")
	key(a, "Shift+F6")
	a.top().(*InputDialog).Edit.Set("file2.txt")
	key(a, "Enter")

	key(a, "Right") // move off OK onto Overwrite
	d := a.top().(*ConfirmDialog)
	if d.Buttons[d.Active] != "Overwrite" {
		t.Fatalf("Right selected %q", d.Buttons[d.Active])
	}
	key(a, "Enter")

	got, err := os.ReadFile(filepath.Join(data, "file2.txt"))
	if err != nil || string(got) != "hello file1.txt" {
		t.Fatalf("file2.txt holds %q (%v) after overwriting", got, err)
	}
	if _, err := os.Stat(filepath.Join(data, "file1.txt")); !os.IsNotExist(err) {
		t.Errorf("file1.txt should be gone, stat says %v", err)
	}
	if a.statusErr {
		t.Errorf("unexpected error: %s", a.status)
	}
	// The cursor follows the entry to its new name.
	if cur := a.tab().Current(); cur == nil || cur.Name != "file2.txt" {
		t.Errorf("the cursor is on %v", cur)
	}
}

// With deletes going to the Recycle Bin the box says so, which is what
// makes overwriting by rename recoverable.
func TestRenameOverwriteMentionsTheTrash(t *testing.T) {
	a, _ := testApp(t)
	a.cfg.DeleteToTrash = true
	a.tab().SetCursorOn("file1.txt")
	key(a, "Shift+F6")
	a.top().(*InputDialog).Edit.Set("file2.txt")
	key(a, "Enter")
	if !strings.Contains(screenText(a), "to the "+trashName+" first") {
		t.Errorf("the box should say where the old entry goes:\n%s", screenText(a))
	}
	key(a, "Esc") // do not actually trash anything in a test
}

// A directory in the way is not offered for overwriting: that would mean
// deleting a whole tree, which is not what renaming a file means.
func TestRenameOntoADirectoryOffersNoOverwrite(t *testing.T) {
	a, data := testApp(t)
	a.tab().SetCursorOn("file1.txt")
	key(a, "Shift+F6")
	a.top().(*InputDialog).Edit.Set("alpha") // an existing directory
	key(a, "Enter")

	d, ok := a.top().(*ConfirmDialog)
	if !ok {
		t.Fatalf("expected the clash box, got %T", a.top())
	}
	if got := strings.Join(d.Buttons, "|"); got != "OK" {
		t.Fatalf("buttons are %q, want only OK", got)
	}
	if !strings.Contains(screenText(a), "A directory of that name is in the way") {
		t.Errorf("the box should say why:\n%s", screenText(a))
	}
	key(a, "Enter")
	if fi, err := os.Stat(filepath.Join(data, "alpha")); err != nil || !fi.IsDir() {
		t.Error("the directory should still be there")
	}
}

// A free name still renames, and changing only the case of a name is not
// treated as a clash with itself.
func TestRenameStillWorks(t *testing.T) {
	a, data := testApp(t)
	a.tab().SetCursorOn("file1.txt")
	key(a, "Shift+F6")
	a.top().(*InputDialog).Edit.Set("renamed.txt")
	key(a, "Enter")
	if len(a.dialogs) != 0 {
		t.Fatalf("a free name should just rename, got %T", a.top())
	}
	if _, err := os.Stat(filepath.Join(data, "renamed.txt")); err != nil {
		t.Fatal("the rename did not happen:", err)
	}

	a.tab().SetCursorOn("renamed.txt")
	key(a, "Shift+F6")
	a.top().(*InputDialog).Edit.Set("RENAMED.TXT")
	key(a, "Enter")
	if len(a.dialogs) != 0 {
		t.Fatalf("changing only the case is not a clash, got %T", a.top())
	}
	ents, err := os.ReadDir(data)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range ents {
		if e.Name() == "RENAMED.TXT" {
			found = true
		}
	}
	if !found {
		t.Error("the case change did not take")
	}
}

// Where there is no Recycle Bin, Overwrite says it deletes for good, and
// does that, instead of promising the bin while the shell deletes anyway.
func TestRenameOverwriteWithoutARecycleBin(t *testing.T) {
	a, data := testApp(t)
	old := trashAvailable
	trashAvailable = func(string) bool { return false }
	defer func() { trashAvailable = old }()
	a.cfg.DeleteToTrash = true
	a.tab().SetCursorOn("file1.txt")
	key(a, "Shift+F6")
	a.top().(*InputDialog).Edit.Set("file2.txt")
	key(a, "Enter")
	if txt := screenText(a); !strings.Contains(txt, "Overwrite deletes the entry in the way for good.") {
		t.Fatalf("the box should say the entry is deleted for good:\n%s", txt)
	}
	key(a, "Right")
	key(a, "Enter")
	if got, err := os.ReadFile(filepath.Join(data, "file2.txt")); err != nil || string(got) != "hello file1.txt" {
		t.Fatalf("file2.txt holds %q (%v)", got, err)
	}
}

// A read-only file in the way is replaced too: Windows refuses to rename
// onto one, which deleting it first used to get round.
func TestRenameOverwriteReadOnly(t *testing.T) {
	a, data := testApp(t)
	a.cfg.DeleteToTrash = false
	if err := os.Chmod(filepath.Join(data, "file2.txt"), 0o444); err != nil {
		t.Fatal(err)
	}
	a.tab().SetCursorOn("file1.txt")
	key(a, "Shift+F6")
	a.top().(*InputDialog).Edit.Set("file2.txt")
	key(a, "Enter")
	key(a, "Right")
	key(a, "Enter")
	if got, err := os.ReadFile(filepath.Join(data, "file2.txt")); err != nil || string(got) != "hello file1.txt" {
		t.Fatalf("file2.txt holds %q (%v), status %q", got, err, a.status)
	}
	if _, err := os.Stat(filepath.Join(data, "file1.txt")); !os.IsNotExist(err) {
		t.Errorf("file1.txt should be gone, stat says %v", err)
	}
}
