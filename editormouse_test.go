package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func mouse(a *App, x, y int, b tcell.ButtonMask, mod tcell.ModMask) {
	a.handleEvent(tcell.NewEventMouse(x, y, b, mod))
	a.draw()
}

func numbered(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "line %03d of the text\n", i)
	}
	return b.String()
}

// The wheel scrolls the editor's view and leaves the cursor, and with it
// the selection, where it is; the next key goes back to the cursor.
func TestEditorWheelScrollsWithoutTheCursor(t *testing.T) {
	a, _ := testApp(t)
	e, _ := editorOn(t, a, "long.txt", numbered(200))
	key(a, "Shift+Down")
	key(a, "Shift+Down")
	sel := e.selectedText()
	for i := 0; i < 10; i++ {
		mouse(a, 5, 5, tcell.WheelDown, 0)
	}
	if e.top != 10*wheelLines {
		t.Fatalf("top = %d, want %d", e.top, 10*wheelLines)
	}
	if e.row != 2 || e.selectedText() != sel {
		t.Fatalf("the wheel moved the cursor or the selection: row %d, %q", e.row, e.selectedText())
	}
	if !strings.Contains(screenText(a), "line 030") || strings.Contains(screenText(a), "line 002") {
		t.Fatalf("the view did not follow the wheel:\n%s", screenText(a))
	}
	if _, _, visible := a.screen.(tcell.SimulationScreen).GetCursor(); visible {
		t.Fatal("the cursor is drawn although its line is out of view")
	}
	mouse(a, 5, 5, tcell.WheelUp, 0)
	if e.top != 9*wheelLines {
		t.Fatalf("wheel up: top = %d", e.top)
	}
	// It stops at both ends.
	for i := 0; i < 100; i++ {
		mouse(a, 5, 5, tcell.WheelDown, 0)
	}
	if want := len(e.lines) - e.rows(a); e.top != want {
		t.Fatalf("bottom: top = %d, want %d", e.top, want)
	}
	for i := 0; i < 100; i++ {
		mouse(a, 5, 5, tcell.WheelUp, 0)
	}
	if e.top != 0 {
		t.Fatalf("top = %d, want 0", e.top)
	}
	// A key brings the view back to the cursor.
	for i := 0; i < 10; i++ {
		mouse(a, 5, 5, tcell.WheelDown, 0)
	}
	key(a, "Down")
	a.draw()
	if e.row != 3 || e.top > e.row {
		t.Fatalf("after a key: row %d, top %d", e.row, e.top)
	}
	// Ctrl+Up after the wheel takes the cursor into what is shown.
	before := e.top
	for i := 0; i < 10; i++ {
		mouse(a, 5, 5, tcell.WheelDown, 0)
	}
	key(a, "Ctrl+Up")
	a.draw()
	if e.top != before+10*wheelLines-1 || e.row != e.top {
		t.Fatalf("Ctrl+Up after the wheel: row %d, top %d", e.row, e.top)
	}
	typeText(a, "x") // the cursor is in a valid place
}

func TestEditorMouseClickDragAndDoubleClick(t *testing.T) {
	a, _ := testApp(t)
	e, _ := editorOn(t, a, "m.txt", "alpha beta gamma\n\tTabbed line\nshort\n"+numbered(200))

	click := func(x, y int, mod tcell.ModMask) {
		mouse(a, x, y, tcell.ButtonPrimary, mod)
		mouse(a, x, y, tcell.ButtonNone, 0)
	}
	// Row 0 of the screen is the title: text line n is on row n+1.
	click(8, 1, 0)
	if e.row != 0 || e.col != 8 || e.selected {
		t.Fatalf("click: %d,%d selected=%v", e.row, e.col, e.selected)
	}
	// Past the end of a line is its end; a tab is one character.
	click(40, 3, 0)
	if e.row != 2 || e.col != 5 {
		t.Fatalf("click past the end: %d,%d", e.row, e.col)
	}
	click(2, 2, 0)
	if e.row != 1 || e.col != 0 {
		t.Fatalf("click in a tab: %d,%d", e.row, e.col)
	}
	click(5, 2, 0)
	if e.row != 1 || e.col != 2 {
		t.Fatalf("click after a tab: %d,%d", e.row, e.col)
	}
	// Shift+click selects from the cursor.
	click(0, 1, 0)
	click(5, 1, tcell.ModShift)
	if got := e.selectedText(); got != "alpha" {
		t.Fatalf("Shift+click selected %q", got)
	}
	// A drag selects, also backwards and over lines.
	mouse(a, 6, 1, tcell.ButtonPrimary, 0)
	if e.selected {
		t.Fatal("a press alone must drop the selection")
	}
	mouse(a, 10, 1, tcell.ButtonPrimary, 0)
	mouse(a, 10, 1, tcell.ButtonNone, 0)
	if got := e.selectedText(); got != "beta" {
		t.Fatalf("drag selected %q", got)
	}
	mouse(a, 5, 3, tcell.ButtonPrimary, 0)
	mouse(a, 11, 1, tcell.ButtonPrimary, 0)
	mouse(a, 11, 1, tcell.ButtonNone, 0)
	if got := e.selectedText(); got != "gamma\n\tTabbed line\nshort" {
		t.Fatalf("drag over lines selected %q", got)
	}
	// Moving without a button does nothing.
	mouse(a, 0, 1, tcell.ButtonNone, 0)
	if got := e.selectedText(); got != "gamma\n\tTabbed line\nshort" {
		t.Fatalf("motion changed the selection to %q", got)
	}
	// Dragging below the text scrolls.
	rows := e.rows(a)
	mouse(a, 0, rows, tcell.ButtonPrimary, 0)
	for i := 0; i < 5; i++ {
		mouse(a, i, a.h-1, tcell.ButtonPrimary, 0)
	}
	mouse(a, 5, a.h-1, tcell.ButtonNone, 0)
	if e.top != 5 || e.row != rows+4 || !e.selected {
		t.Fatalf("drag past the bottom: top %d, row %d", e.top, e.row)
	}
	// A double click selects the word; typing replaces it.
	key(a, "Ctrl+Home")
	click(7, 1, 0)
	click(7, 1, 0)
	if got := e.selectedText(); got != "beta" {
		t.Fatalf("double click selected %q", got)
	}
	typeText(a, "B")
	if got := string(e.lines[0]); got != "alpha B gamma" {
		t.Fatalf("line = %q", got)
	}
	// A press on the title or the key bar is not a click on the text.
	key(a, "Ctrl+Home")
	mouse(a, 3, 0, tcell.ButtonPrimary, 0)
	mouse(a, 9, 2, tcell.ButtonPrimary, 0)
	mouse(a, 9, 2, tcell.ButtonNone, 0)
	if e.row != 0 || e.col != 0 || e.selected {
		t.Fatalf("press on the title: %d,%d selected=%v", e.row, e.col, e.selected)
	}
}

// A button that went down in another dialog does not select in the editor
// that shows up underneath when that dialog closes.
func TestEditorIgnoresADragStartedElsewhere(t *testing.T) {
	a, _ := testApp(t)
	e, _ := editorOn(t, a, "d.txt", "one two three\nfour\n")
	mouse(a, 4, 1, tcell.ButtonPrimary, 0)
	mouse(a, 4, 1, tcell.ButtonNone, 0)
	a.list("Pick", []ListItem{{Label: "x"}}, func(int, ListItem) {})
	a.draw()
	mouse(a, 0, 0, tcell.ButtonPrimary, 0) // outside the list: closes it
	if a.top() != Dialog(e) {
		t.Fatalf("the list should have closed, top is %T", a.top())
	}
	mouse(a, 9, 2, tcell.ButtonPrimary, 0)
	if e.selected || e.row != 0 || e.col != 4 {
		t.Fatalf("drag from another dialog reached the editor: %d,%d selected=%v", e.row, e.col, e.selected)
	}
}

func TestWheelInViewersAndBoxes(t *testing.T) {
	a, _ := testApp(t)
	v := newViewer("t", numbered(200), false)
	a.push(v)
	a.draw()
	mouse(a, 3, 3, tcell.WheelDown, 0)
	if v.Top != wheelLines {
		t.Fatalf("viewer: top = %d", v.Top)
	}
	mouse(a, 3, 3, tcell.WheelUp, 0)
	mouse(a, 3, 3, tcell.WheelUp, 0)
	if v.Top != 0 {
		t.Fatalf("viewer: top = %d, want 0", v.Top)
	}
	for i := 0; i < 200; i++ {
		mouse(a, 3, 3, tcell.WheelDown, 0)
	}
	if v.Top != v.maxTop(a) {
		t.Fatalf("viewer end: top = %d, want %d", v.Top, v.maxTop(a))
	}
	// Sideways only when lines are not wrapped.
	mouse(a, 3, 3, tcell.WheelDown, tcell.ModShift)
	if v.Left != 0 {
		t.Fatalf("wrapped viewer moved sideways: %d", v.Left)
	}
	key(a, "F2")
	mouse(a, 3, 3, tcell.WheelDown, tcell.ModShift)
	mouse(a, 3, 3, tcell.WheelRight, 0)
	if v.Left != 2*wheelCols {
		t.Fatalf("viewer: left = %d", v.Left)
	}
	key(a, "Esc")

	d := a.textDialog("Note", "a\nbb\nccc\ndddd\neeeee", nil)
	a.draw()
	mouse(a, 3, 3, tcell.WheelUp, 0)
	if d.Row != 1 || d.Col != 2 {
		t.Fatalf("note: %d,%d", d.Row, d.Col)
	}
	mouse(a, 3, 3, tcell.WheelDown, 0)
	mouse(a, 3, 3, tcell.WheelDown, 0)
	if d.Row != 4 {
		t.Fatalf("note: row = %d", d.Row)
	}
}
