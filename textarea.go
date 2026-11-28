package main

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

// taPos is a position in a TextArea: a line and a column within it.
type taPos struct{ row, col int }

func (p taPos) before(q taPos) bool {
	return p.row < q.row || (p.row == q.row && p.col < q.col)
}

// TextArea is a small multi-line edit control for dialogs (the Commands
// box of the user menu editor). Lines are rune slices; there is no undo.
// Selection works as in LineEdit: Shift with the movement keys selects,
// Ctrl+A selects everything, and typing replaces what is selected.
type TextArea struct {
	lines    [][]rune
	row, col int
	top      int
	anchor   taPos // selection anchor; row < 0 when nothing is selected
	page     int   // rows last drawn, for PgUp/PgDn
}

func newTextArea(text string) *TextArea {
	t := &TextArea{}
	t.Set(text)
	return t
}

func (t *TextArea) Set(text string) {
	t.lines = nil
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		t.lines = append(t.lines, []rune(l))
	}
	t.row, t.col, t.top = 0, 0, 0
	t.anchor = taPos{row: -1}
}

// String returns the text with "\n" between lines and no trailing newline.
func (t *TextArea) String() string {
	parts := make([]string, len(t.lines))
	for i, l := range t.lines {
		parts[i] = string(l)
	}
	return strings.Join(parts, "\n")
}

func (t *TextArea) clampCol() {
	if t.col > len(t.lines[t.row]) {
		t.col = len(t.lines[t.row])
	}
	if t.col < 0 {
		t.col = 0
	}
}

func (t *TextArea) cur() taPos { return taPos{t.row, t.col} }

func (t *TextArea) end() taPos {
	last := len(t.lines) - 1
	return taPos{last, len(t.lines[last])}
}

// Selection returns the selected range [from, to).
func (t *TextArea) Selection() (from, to taPos, ok bool) {
	if t.anchor.row < 0 || t.anchor == t.cur() {
		return taPos{}, taPos{}, false
	}
	from, to = t.anchor, t.cur()
	if to.before(from) {
		from, to = to, from
	}
	return from, to, true
}

func (t *TextArea) SelectedText() string {
	from, to, ok := t.Selection()
	if !ok {
		return ""
	}
	if from.row == to.row {
		return string(t.lines[from.row][from.col:to.col])
	}
	parts := []string{string(t.lines[from.row][from.col:])}
	for r := from.row + 1; r < to.row; r++ {
		parts = append(parts, string(t.lines[r]))
	}
	parts = append(parts, string(t.lines[to.row][:to.col]))
	return strings.Join(parts, "\n")
}

// deleteSelection removes the selected text and reports whether there was
// one. The lines it spanned are joined into one.
func (t *TextArea) deleteSelection() bool {
	from, to, ok := t.Selection()
	t.anchor = taPos{row: -1}
	if !ok {
		return false
	}
	head := append([]rune{}, t.lines[from.row][:from.col]...)
	t.lines[from.row] = append(head, t.lines[to.row][to.col:]...)
	t.lines = append(t.lines[:from.row+1], t.lines[to.row+1:]...)
	t.row, t.col = from.row, from.col
	return true
}

// move runs a cursor movement, extending the selection when shift is held
// and dropping it otherwise.
func (t *TextArea) move(shift bool, row, col int) {
	if shift {
		if t.anchor.row < 0 {
			t.anchor = t.cur()
		}
	} else {
		t.anchor = taPos{row: -1}
	}
	t.row = clampInt(row, 0, len(t.lines)-1)
	t.col = col
	t.clampCol()
}

func (t *TextArea) insert(s string) {
	t.deleteSelection()
	for _, r := range s {
		if r == '\r' {
			continue
		}
		if r == '\n' {
			t.newline()
			continue
		}
		l := t.lines[t.row]
		l = append(l[:t.col], append([]rune{r}, l[t.col:]...)...)
		t.lines[t.row] = l
		t.col++
	}
}

func (t *TextArea) newline() {
	l := t.lines[t.row]
	rest := append([]rune{}, l[t.col:]...)
	t.lines[t.row] = l[:t.col]
	t.lines = append(t.lines[:t.row+1], append([][]rune{rest}, t.lines[t.row+1:]...)...)
	t.row++
	t.col = 0
}

// left and right are the positions one character either side of the
// cursor, stepping over the line break at the ends.
func (t *TextArea) left() (int, int) {
	if t.col > 0 {
		return t.row, t.col - 1
	}
	if t.row > 0 {
		return t.row - 1, len(t.lines[t.row-1])
	}
	return 0, 0
}

func (t *TextArea) right() (int, int) {
	if t.col < len(t.lines[t.row]) {
		return t.row, t.col + 1
	}
	if t.row < len(t.lines)-1 {
		return t.row + 1, 0
	}
	return t.row, t.col
}

func (t *TextArea) wordLeft() (int, int) {
	if t.col == 0 {
		return t.left()
	}
	l, c := t.lines[t.row], t.col
	for c > 0 && !isWordRune(l[c-1]) {
		c--
	}
	for c > 0 && isWordRune(l[c-1]) {
		c--
	}
	return t.row, c
}

func (t *TextArea) wordRight() (int, int) {
	l := t.lines[t.row]
	if t.col >= len(l) {
		return t.right()
	}
	c := t.col
	for c < len(l) && isWordRune(l[c]) {
		c++
	}
	for c < len(l) && !isWordRune(l[c]) {
		c++
	}
	return t.row, c
}

// HandleKey edits the text; it returns false for keys it does not use.
func (t *TextArea) HandleKey(ev *tcell.EventKey, a *App) bool {
	name := keyName(ev)
	// Keys whose own name carries Shift, and the whole-text ones.
	switch name {
	case "Ctrl+A":
		t.anchor = taPos{0, 0}
		t.row, t.col = t.end().row, t.end().col
		return true
	case "Ctrl+C", "Ctrl+Insert":
		if s := t.SelectedText(); s != "" && a != nil {
			a.setClipboard(s)
		}
		return true
	case "Ctrl+X":
		if s := t.SelectedText(); s != "" && a != nil {
			a.setClipboard(s)
			t.deleteSelection()
		}
		return true
	case "Ctrl+V", "Shift+Insert":
		if a != nil {
			t.insert(a.pasteText())
		}
		return true
	case "Ctrl+K":
		if !t.deleteSelection() {
			t.lines[t.row] = t.lines[t.row][:t.col]
		}
		return true
	case "Ctrl+Y":
		t.anchor = taPos{row: -1}
		if len(t.lines) > 1 {
			t.lines = append(t.lines[:t.row], t.lines[t.row+1:]...)
			if t.row >= len(t.lines) {
				t.row = len(t.lines) - 1
			}
		} else {
			t.lines[0] = nil
		}
		t.clampCol()
		return true
	}

	shift := strings.Contains(name, "Shift+")
	switch strings.ReplaceAll(name, "Shift+", "") {
	case "Left":
		if from, _, ok := t.Selection(); ok && !shift {
			t.move(false, from.row, from.col)
			break
		}
		r, c := t.left()
		t.move(shift, r, c)
	case "Right":
		if _, to, ok := t.Selection(); ok && !shift {
			t.move(false, to.row, to.col)
			break
		}
		r, c := t.right()
		t.move(shift, r, c)
	case "Ctrl+Left":
		r, c := t.wordLeft()
		t.move(shift, r, c)
	case "Ctrl+Right":
		r, c := t.wordRight()
		t.move(shift, r, c)
	case "Up":
		t.move(shift, t.row-1, t.col)
	case "Down":
		t.move(shift, t.row+1, t.col)
	case "PgUp":
		t.move(shift, t.row-maxInt(1, t.page), t.col)
	case "PgDn":
		t.move(shift, t.row+maxInt(1, t.page), t.col)
	case "Home":
		t.move(shift, t.row, 0)
	case "End", "Ctrl+E":
		t.move(shift, t.row, len(t.lines[t.row]))
	case "Ctrl+Home":
		t.move(shift, 0, 0)
	case "Ctrl+End":
		e := t.end()
		t.move(shift, e.row, e.col)
	case "Enter":
		t.deleteSelection()
		t.newline()
	case "Backspace":
		if t.deleteSelection() {
			break
		}
		if t.col > 0 {
			l := t.lines[t.row]
			t.lines[t.row] = append(l[:t.col-1], l[t.col:]...)
			t.col--
		} else if t.row > 0 {
			prev := t.lines[t.row-1]
			t.col = len(prev)
			t.lines[t.row-1] = append(prev, t.lines[t.row]...)
			t.lines = append(t.lines[:t.row], t.lines[t.row+1:]...)
			t.row--
		}
	case "Delete":
		if t.deleteSelection() {
			break
		}
		l := t.lines[t.row]
		if t.col < len(l) {
			t.lines[t.row] = append(l[:t.col], l[t.col+1:]...)
		} else if t.row < len(t.lines)-1 {
			t.lines[t.row] = append(l, t.lines[t.row+1]...)
			t.lines = append(t.lines[:t.row+1], t.lines[t.row+2:]...)
		}
	default:
		if ev.Key() == tcell.KeyRune && ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) == 0 {
			t.insert(string(ev.Rune()))
			return true
		}
		return false
	}
	return true
}

// Draw paints the text in the given box and places the cursor when focused.
func (t *TextArea) Draw(a *App, x, y, w, h int, st tcell.Style, focused bool) {
	if h < 1 {
		return
	}
	t.page = h
	if t.row < t.top {
		t.top = t.row
	}
	if t.row >= t.top+h {
		t.top = t.row - h + 1
	}
	a.fill(x, y, w, h, st)
	from, to, hasSel := t.Selection()
	for i := 0; i < h; i++ {
		li := t.top + i
		if li >= len(t.lines) {
			break
		}
		line := t.lines[li]
		if !hasSel || li < from.row || li > to.row {
			a.print(x, y+i, w, st, fitLeft(string(line), w))
			continue
		}
		// The selected part of this line is reversed, the rest is not.
		s, e := 0, len(line)
		if li == from.row {
			s = from.col
		}
		if li == to.row {
			e = to.col
		}
		cx := x
		cx += a.print(cx, y+i, x+w-cx, st, string(line[:s]))
		cx += a.print(cx, y+i, x+w-cx, st.Reverse(true), string(line[s:e]))
		a.print(cx, y+i, x+w-cx, st, string(line[e:]))
	}
	if focused {
		cx := runewidth.StringWidth(string(t.lines[t.row][:t.col]))
		if cx < w {
			a.screen.ShowCursor(x+cx, y+t.row-t.top)
		}
	}
}
