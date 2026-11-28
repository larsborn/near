package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Renaming onto a name that is taken is refused, and says so in a box
// rather than a one-line status message: the two names usually differ by
// a single letter, which is exactly when a quiet refusal looks like
// nothing happening at all.
func TestRenameOntoAnExistingNameExplainsItself(t *testing.T) {
	a, data := testApp(t)
	a.tab().SetCursorOn("file1.txt")
	key(a, "Shift+F6")
	a.top().(*InputDialog).Edit.Set("file2.txt")
	key(a, "Enter")

	if _, ok := a.top().(*ConfirmDialog); !ok {
		t.Fatalf("expected a box explaining the clash, got %T", a.top())
	}
	screen := screenText(a)
	for _, want := range []string{
		"Cannot rename",
		filepath.Join("001", "data", "file2.txt"),
		"existing",
		"new",
		"That name is taken, so nothing was renamed.",
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("the box does not show %q:\n%s", want, screen)
		}
	}

	key(a, "Enter") // OK
	if len(a.dialogs) != 0 {
		t.Errorf("OK should close the box, %d left", len(a.dialogs))
	}
	// Both files are untouched.
	for name, want := range map[string]string{"file1.txt": "hello file1.txt", "file2.txt": "hello file2.txt"} {
		got, err := os.ReadFile(filepath.Join(data, name))
		if err != nil || string(got) != want {
			t.Errorf("%s holds %q (%v), want %q", name, got, err, want)
		}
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
