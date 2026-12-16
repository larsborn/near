package main

import "testing"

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
