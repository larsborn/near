package main

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// taKey feeds a key to the area, as the dialog around it does.
func taKey(t *TextArea, a *App, name string) {
	t.HandleKey(eventFor(name), a)
}

func taType(t *TextArea, a *App, s string) {
	for _, r := range s {
		t.HandleKey(tcell.NewEventKey(tcell.KeyRune, r, 0), a)
	}
}

// The multi-line box selects like the single-line one: Ctrl+A takes
// everything and what is typed next replaces it.
func TestTextAreaSelectAll(t *testing.T) {
	a, _ := testApp(t)
	ta := newTextArea("first line\nsecond line\nthird")
	taKey(ta, a, "Ctrl+A")
	if got := ta.SelectedText(); got != "first line\nsecond line\nthird" {
		t.Fatalf("Ctrl+A selected %q", got)
	}
	taType(ta, a, "new")
	if got := ta.String(); got != "new" {
		t.Fatalf("typing over the selection left %q", got)
	}
	if ta.row != 0 || ta.col != 3 {
		t.Errorf("cursor at %d,%d, want 0,3", ta.row, ta.col)
	}
}

// Shift with the movement keys selects, within a line and across lines.
func TestTextAreaShiftSelection(t *testing.T) {
	a, _ := testApp(t)
	ta := newTextArea("abcdef\nghijkl\nmnopqr")

	taKey(ta, a, "Shift+Right")
	taKey(ta, a, "Shift+Right")
	if got := ta.SelectedText(); got != "ab" {
		t.Fatalf("two Shift+Right selected %q", got)
	}
	// Shift+Down keeps the anchor and takes the rest of the first line.
	taKey(ta, a, "Shift+Down")
	if got := ta.SelectedText(); got != "abcdef\ngh" {
		t.Fatalf("Shift+Down selected %q", got)
	}
	taKey(ta, a, "Shift+End")
	if got := ta.SelectedText(); got != "abcdef\nghijkl" {
		t.Fatalf("Shift+End selected %q", got)
	}
	// Moving without Shift drops it, collapsing to the far end.
	taKey(ta, a, "Right")
	if _, _, ok := ta.Selection(); ok {
		t.Error("a plain Right should drop the selection")
	}
	if ta.row != 1 || ta.col != 6 {
		t.Errorf("cursor at %d,%d, want the end of the selection 1,6", ta.row, ta.col)
	}

	// Backwards selection reads the same way round.
	taKey(ta, a, "Ctrl+End")
	taKey(ta, a, "Shift+Up")
	taKey(ta, a, "Shift+Home")
	if got := ta.SelectedText(); got != "ghijkl\nmnopqr" {
		t.Fatalf("selecting upwards gave %q", got)
	}
}

// Ctrl+C, Ctrl+X and Ctrl+V work on the selection.
func TestTextAreaClipboard(t *testing.T) {
	a, _ := testApp(t)
	ta := newTextArea("one\ntwo\nthree")
	taKey(ta, a, "Shift+Down")
	taKey(ta, a, "Shift+End")
	taKey(ta, a, "Ctrl+C")
	if a.clipboard != "one\ntwo" {
		t.Fatalf("Ctrl+C put %q on the clipboard", a.clipboard)
	}
	if ta.String() != "one\ntwo\nthree" {
		t.Fatalf("Ctrl+C changed the text: %q", ta.String())
	}

	taKey(ta, a, "Ctrl+X")
	if a.clipboard != "one\ntwo" || ta.String() != "\nthree" {
		t.Fatalf("after Ctrl+X: clipboard %q, text %q", a.clipboard, ta.String())
	}
	taKey(ta, a, "Ctrl+V")
	if got := ta.String(); got != "one\ntwo\nthree" {
		t.Fatalf("Ctrl+V gave %q", got)
	}
}

// Backspace and Delete remove the selection rather than one character.
func TestTextAreaDeleteSelection(t *testing.T) {
	a, _ := testApp(t)
	for _, k := range []string{"Backspace", "Delete"} {
		ta := newTextArea("keep\nDROP ME\nkeep too")
		taKey(ta, a, "Down")
		taKey(ta, a, "Shift+End")
		taKey(ta, a, k)
		if got := ta.String(); got != "keep\n\nkeep too" {
			t.Errorf("%s on a selection gave %q", k, got)
		}
		if _, _, ok := ta.Selection(); ok {
			t.Errorf("%s left a selection behind", k)
		}
	}
	// Enter over a selection replaces it with a line break.
	ta := newTextArea("abc\ndef")
	taKey(ta, a, "Ctrl+A")
	taKey(ta, a, "Enter")
	if got := ta.String(); got != "\n" {
		t.Errorf("Enter over everything gave %q", got)
	}
}

// Word and whole-text movement, with and without Shift.
func TestTextAreaWordAndDocumentMovement(t *testing.T) {
	a, _ := testApp(t)
	ta := newTextArea("alpha beta gamma\nsecond")
	taKey(ta, a, "Ctrl+Right")
	if ta.col != 6 {
		t.Errorf("Ctrl+Right stopped at %d, want 6", ta.col)
	}
	taKey(ta, a, "Ctrl+Shift+Right")
	if got := ta.SelectedText(); got != "beta " {
		t.Errorf("Ctrl+Shift+Right selected %q", got)
	}
	taKey(ta, a, "Ctrl+End")
	if ta.row != 1 || ta.col != 6 {
		t.Errorf("Ctrl+End went to %d,%d", ta.row, ta.col)
	}
	taKey(ta, a, "Ctrl+Shift+Home")
	if got := ta.SelectedText(); got != "alpha beta gamma\nsecond" {
		t.Errorf("Ctrl+Shift+Home selected %q", got)
	}
}

// The selection is visible: selected cells are drawn reversed.
func TestTextAreaDrawsTheSelection(t *testing.T) {
	a, _ := testApp(t)
	ta := newTextArea("abcdef")
	taKey(ta, a, "Shift+Right")
	taKey(ta, a, "Shift+Right")
	taKey(ta, a, "Shift+Right")
	st := a.theme.Dialog
	ta.Draw(a, 2, 1, 20, 3, st, true)
	a.screen.Show()

	reversed := 0
	for x := 2; x < 8; x++ {
		_, _, cs, _ := a.screen.GetContent(x, 1)
		_, _, attr := cs.Decompose()
		if attr&tcell.AttrReverse != 0 {
			reversed++
		}
	}
	if reversed != 3 {
		t.Errorf("%d cells drawn reversed, want the 3 selected ones", reversed)
	}
}

// The keys reach the box through the Edit user menu dialog, which is where
// this was reported from.
func TestUserMenuCommandsBoxSelects(t *testing.T) {
	a, _ := testApp(t)
	d := &MenuItemDialog{hot: newLineEdit("u"), label: newLineEdit("PDF Unlock"), cmds: newTextArea("one\ntwo")}
	a.push(d)
	d.focus = 2 // the Commands box

	key(a, "Ctrl+A")
	if got := d.cmds.SelectedText(); got != "one\ntwo" {
		t.Fatalf("Ctrl+A in the Commands box selected %q", got)
	}
	typeText(a, "x")
	if got := d.cmds.String(); got != "x" {
		t.Fatalf("typing over the selection left %q", got)
	}
	key(a, "Ctrl+A")
	key(a, "Ctrl+C")
	if a.clipboard != "x" {
		t.Errorf("Ctrl+C in the Commands box put %q on the clipboard", a.clipboard)
	}
	if !strings.Contains(screenText(a), "Edit user menu") {
		t.Error("the dialog should still be up")
	}
}
