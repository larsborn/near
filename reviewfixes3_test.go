package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// A double-width character in a one-cell-wide area must not wrap for ever.
func TestWrapLineEndsWithAWideCharacterInOneCell(t *testing.T) {
	done := make(chan []conLine, 1)
	go func() { done <- wrapLine(conLine{{"世界a", tcell.StyleDefault}}, 1) }()
	select {
	case rows := <-done:
		if len(rows) != 3 {
			t.Errorf("%d rows, want one per character", len(rows))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("wrapLine did not return")
	}
}

// An input box places characters by the cells they take: wide ones take
// two, and the cursor stands after them accordingly.
func TestLineEditDrawsWideCharacters(t *testing.T) {
	a, _ := testApp(t)
	a.draw()
	e := newLineEdit("日本語x")
	e.Draw(a, 5, 2, 20, a.theme.Dialog, true)
	a.screen.Show()
	sim := a.screen.(tcell.SimulationScreen)
	cellAt := func(x int) rune {
		r, _, _, _ := a.screen.GetContent(x, 2)
		return r
	}
	for x, want := range map[int]rune{5: '日', 7: '本', 9: '語', 11: 'x'} {
		if got := cellAt(x); got != want {
			t.Errorf("column %d holds %q, want %q", x, got, want)
		}
	}
	if cx, cy, vis := sim.GetCursor(); !vis || cx != 12 || cy != 2 {
		t.Errorf("cursor at %d,%d (visible %v), want 12,2", cx, cy, vis)
	}

	// In a field too narrow for all of it, the end with the cursor shows.
	e.Draw(a, 5, 4, 4, a.theme.Dialog, true)
	a.screen.Show()
	if cx, _, _ := sim.GetCursor(); cx < 5 || cx >= 9 {
		t.Errorf("the cursor left the field: column %d", cx)
	}
}

// What is typed into a "!?prompt!" is text: its exclamation marks come
// out as typed instead of being read as FAR symbols, and it cannot itself
// start another prompt.
func TestPromptAnswersAreNotTemplates(t *testing.T) {
	a, _ := testApp(t)
	var got string
	a.askPrompts("echo !?Say?hello! !.! !!", "Test", func(s string) { got = s })
	d, ok := a.top().(*InputDialog)
	if !ok {
		t.Fatalf("expected a prompt, got %T", a.top())
	}
	if d.Prompt != "Say:" || d.Edit.String() != "hello" {
		t.Errorf("prompt %q with default %q", d.Prompt, d.Edit.String())
	}
	d.Edit.Set("Done! and !?more!")
	key(a, "Enter")
	if len(a.dialogs) != 0 {
		t.Fatalf("the answer was taken for another prompt: %T", a.top())
	}
	line := expandApply(got, "/dir", Entry{Name: "file.txt"}, "", "")
	if want := "echo Done! and !?more! file.txt !"; line != want {
		t.Errorf("expanded to %q, want %q", line, want)
	}

	// Two prompts are still both asked, in order.
	got = ""
	a.askPrompts("!?A?! + !?B?!", "Test", func(s string) { got = s })
	a.top().(*InputDialog).Edit.Set("1")
	key(a, "Enter")
	a.top().(*InputDialog).Edit.Set("2")
	key(a, "Enter")
	if got != "1 + 2" {
		t.Errorf("two prompts gave %q", got)
	}
}

// The list file written for "!@!" does not stay in the temp directory.
func TestListFilesAreRemoved(t *testing.T) {
	a, _ := testApp(t)
	first, err := a.newListFile(a.tab().Path, a.tab().Targets())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatal("the list file should exist while it may be used")
	}
	second, _ := a.newListFile(a.tab().Path, a.tab().Targets())
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Error("the earlier list file should be gone once nothing can be using it")
	}
	a.removeListFiles()
	if _, err := os.Stat(second); !os.IsNotExist(err) {
		t.Error("quitting should remove the list file")
	}
}

// The session is written when a command is run, not only on a clean quit.
func TestSessionIsSavedAlongTheWay(t *testing.T) {
	a, _ := testApp(t)
	a.addHistory("echo remembered")
	st := loadState(a.cfg.dir)
	if st == nil || len(st.History) == 0 || st.History[len(st.History)-1] != "echo remembered" {
		t.Fatalf("the command is not in the saved session: %+v", st)
	}
}

// Quitting with a transfer running waits for the worker to stop and tidy
// up, so no half-written file is left behind.
func TestQuitWaitsForTheTransferToStop(t *testing.T) {
	a, data := testApp(t)
	other := a.other().Path
	big := filepath.Join(data, "big.bin")
	if err := os.WriteFile(big, make([]byte, 3*copyChunk), 0o644); err != nil {
		t.Fatal(err)
	}
	copyPace = func() { time.Sleep(150 * time.Millisecond) }
	defer func() { copyPace = nil }()
	a.reloadAll()
	a.tab().SetCursorOn("big.bin")
	a.doCopyOrMove(a.tab(), a.tab().Targets(), other, false, copyOptions{Background: true})
	waitFor(t, "the copy to start writing", func() bool {
		ents, _ := os.ReadDir(other)
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), copyPartPrefix) {
				return true
			}
		}
		return false
	})
	a.doAction("quit")
	if _, ok := a.top().(*ConfirmDialog); !ok {
		t.Fatalf("quitting with a transfer running should ask, got %T", a.top())
	}
	key(a, "Enter") // Quit
	if !a.quit {
		t.Fatal("NEAR should be quitting")
	}
	if a.transfers.active() {
		t.Error("the worker was still busy when quit returned")
	}
	assertNoPartFiles(t, other)
	if _, err := os.Stat(filepath.Join(other, "big.bin")); !os.IsNotExist(err) {
		t.Errorf("a cancelled copy should leave no destination file: %v", err)
	}
}

// A panic in a goroutine still gets through after the terminal was given
// back: guard restores, it does not swallow.
func TestGuardPassesThePanicOn(t *testing.T) {
	got := make(chan any, 1)
	go func() {
		defer func() { got <- recover() }()
		defer guard()
		panic("boom")
	}()
	if r := <-got; r != "boom" {
		t.Errorf("the panic arrived as %v", r)
	}
}
