package main

import "github.com/gdamore/tcell/v2"

// EventSummon is posted when something outside NEAR asks for the search
// dialog: a global hotkey that has just brought NEAR's window to the front
// (see summon_windows.go). It is a request, not a key: Ctrl+F sent to the
// window would mean "find" in the viewer, type into an input box, or be
// bound to something else altogether.
type EventSummon struct{ tcell.EventTime }

// summonSearch opens the search dialog over whatever is on screen, unless
// it is what the user is already looking at.
func (a *App) summonSearch() {
	if n := len(a.dialogs); n > 0 {
		if _, ok := a.dialogs[n-1].(*SearchDialog); ok {
			return
		}
	}
	a.qsActive = false
	a.showSearch()
}
