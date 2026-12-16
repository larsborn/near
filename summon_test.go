package main

import (
	"os"
	"path/filepath"
	"testing"
)

func topIsSearch(a *App) bool {
	if n := len(a.dialogs); n > 0 {
		_, ok := a.dialogs[n-1].(*SearchDialog)
		return ok
	}
	return false
}

// A summon opens the search dialog, over another dialog too, and a second
// one does not stack a second search on the first.
func TestSummonOpensSearch(t *testing.T) {
	a, _ := testApp(t)
	a.handleEvent(&EventSummon{})
	if len(a.dialogs) != 1 || !topIsSearch(a) {
		t.Fatalf("summon should open the search dialog, dialogs=%d", len(a.dialogs))
	}
	a.handleEvent(&EventSummon{})
	if len(a.dialogs) != 1 {
		t.Fatalf("a second summon stacked a dialog: %d", len(a.dialogs))
	}
	key(a, "Esc")

	key(a, "F7") // the make-directory input box: Ctrl+F as a key would not get past it
	if len(a.dialogs) != 1 || topIsSearch(a) {
		t.Fatalf("F7 should have opened an input box, dialogs=%d", len(a.dialogs))
	}
	a.handleEvent(&EventSummon{})
	if len(a.dialogs) != 2 || !topIsSearch(a) {
		t.Fatalf("summon should open the search over a dialog, dialogs=%d", len(a.dialogs))
	}
}

// A search dialog buried under another dialog (its own context menu here)
// is brought back to the top, not stacked a second time: results go to the
// first search dialog in the stack, and a second one never saw its own.
func TestSummonLiftsABuriedSearch(t *testing.T) {
	a, _ := testApp(t)
	a.handleEvent(&EventSummon{})
	search := a.top()
	a.confirm("Over the search", []string{"x"}, []string{"OK"}, func(int) {}) // anything over it
	a.handleEvent(&EventSummon{})
	if len(a.dialogs) != 2 || a.top() != search {
		t.Fatalf("the open search should be lifted to the top, dialogs=%d top=%T", len(a.dialogs), a.top())
	}
	key(a, "Esc")
	if len(a.dialogs) != 1 || topIsSearch(a) {
		t.Fatalf("the dialog it was lifted over should be left underneath, dialogs=%d", len(a.dialogs))
	}
}

// A summon ends a quick search in progress.
func TestSummonEndsQuickSearch(t *testing.T) {
	a, _ := testApp(t)
	key(a, "Alt+p")
	if !a.qsActive {
		t.Fatal("Alt+p should start a quick search")
	}
	a.handleEvent(&EventSummon{})
	if a.qsActive || !topIsSearch(a) {
		t.Fatalf("summon should end the quick search and open the search: qs=%v", a.qsActive)
	}
}

// A copy that finishes while a summoned search covers its progress box
// still closes that box.
func TestTransferBoxClosesUnderASummonedSearch(t *testing.T) {
	a, data := testApp(t)
	other := filepath.Join(filepath.Dir(data), "dest")
	os.MkdirAll(other, 0o755)
	a.navigate(a.other(), other, "")
	a.tab().SetCursorOn("photo.jpg")
	key(a, "F5")
	key(a, "Enter")
	if _, ok := a.top().(*TransferDialog); !ok {
		t.Fatalf("expected the progress box, got %T", a.top())
	}
	// Before any event of the transfer is handled, so it cannot have closed.
	a.handleEvent(&EventSummon{})
	waitTransfers(t, a)
	if len(a.dialogs) != 1 || !topIsSearch(a) {
		t.Fatalf("only the search should be left, dialogs=%d", len(a.dialogs))
	}
}
