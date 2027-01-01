package main

import (
	"time"

	"github.com/gdamore/tcell/v2"
)

// doubleClick is the longest gap between two clicks counted as one.
const doubleClick = 400 * time.Millisecond

const wheelMask = tcell.WheelUp | tcell.WheelDown | tcell.WheelLeft | tcell.WheelRight

// wheelLines is how far one notch of the wheel scrolls a text, wheelCols
// how far a horizontal one does (the step of Left/Right in the viewers).
const (
	wheelLines = 3
	wheelCols  = 8
)

// wheelDelta turns the wheel bits of a mouse event into lines and columns
// to scroll by. Shift+wheel is the horizontal wheel of a mouse without one.
func wheelDelta(ev *tcell.EventMouse) (dy, dx int) {
	b := ev.Buttons()
	switch {
	case b&tcell.WheelUp != 0:
		dy = -wheelLines
	case b&tcell.WheelDown != 0:
		dy = wheelLines
	}
	switch {
	case b&tcell.WheelLeft != 0:
		dx = -wheelCols
	case b&tcell.WheelRight != 0:
		dx = wheelCols
	}
	if ev.Modifiers()&tcell.ModShift != 0 && dx == 0 {
		dy, dx = 0, dy/wheelLines*wheelCols
	}
	return dy, dx
}

// panelAt returns the panel and entry index under a screen position, or
// -1 when the position is not on a panel's entry rows.
func (a *App) panelAt(x, y int) (panel, entry int) {
	for i, r := range a.panelRect {
		if r.w == 0 || !a.panelVisible(i) || x < r.x || x >= r.x+r.w || y < r.y || y >= r.y+r.h {
			continue
		}
		row := y - (r.y + 3) // rows above the entries: border, path, header
		t := a.panels[i].Tab()
		if row < 0 || row >= a.listRows(i) || t.Top+row >= len(t.Entries) {
			return i, -1
		}
		return i, t.Top + row
	}
	return -1, -1
}

// handleMouse: left click moves the cursor (and the active panel), a
// double click opens the entry, right click opens its context menu, the
// wheel scrolls the listing under it without moving the cursor. A dialog
// gets the mouse only if it is a mouseDialog.
func (a *App) handleMouse(ev *tcell.EventMouse) {
	buttons := ev.Buttons()
	pressed := buttons &^ a.lastButtons // newly pressed buttons only
	a.lastButtons = buttons &^ wheelMask
	x, y := ev.Position()
	if buttons&tcell.ButtonPrimary == 0 {
		a.dragOwner = nil
	}
	if len(a.dialogs) > 0 {
		// Dialogs get presses and wheel motion; releases are not passed on,
		// and a drag only goes to the dialog the button went down in.
		top := a.top()
		wheel := buttons & wheelMask
		if md, ok := top.(mouseDialog); ok && (pressed != 0 || wheel != 0) {
			if _, drags := top.(dragDialog); drags && pressed&tcell.ButtonPrimary != 0 {
				a.dragOwner = top
			}
			md.HandleMouse(a, tcell.NewEventMouse(x, y, pressed|wheel, ev.Modifiers()))
		} else if dd, ok := top.(dragDialog); ok && a.dragOwner == top && buttons&tcell.ButtonPrimary != 0 {
			dd.HandleDrag(a, x, y)
		}
		return
	}
	if a.consoleMouse(ev, pressed, buttons) {
		return
	}
	if pressed != 0 {
		a.sel = conSelection{} // a click elsewhere drops the marking
	}
	if a.hideAll {
		return
	}
	panel, entry := a.panelAt(x, y)
	if panel < 0 {
		return
	}
	t := a.panels[panel].Tab()
	switch {
	case buttons&tcell.WheelUp != 0:
		t.Scroll(-wheelLines, a.listRows(panel))
	case buttons&tcell.WheelDown != 0:
		t.Scroll(wheelLines, a.listRows(panel))
	case pressed&tcell.ButtonPrimary != 0:
		a.active = panel
		a.qsActive = false
		if entry >= 0 {
			t.Cursor, t.free = entry, false
			now := time.Now()
			if now.Sub(a.lastClick) < doubleClick && a.lastClickAt == [2]int{panel, entry} {
				a.lastClick = time.Time{}
				a.enterCurrent()
				return
			}
			a.lastClick, a.lastClickAt = now, [2]int{panel, entry}
		}
	case pressed&tcell.ButtonSecondary != 0:
		a.active = panel
		if entry >= 0 {
			t.Cursor, t.free = entry, false
			a.showContextMenu()
		}
	}
}
