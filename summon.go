package main

import "github.com/gdamore/tcell/v2"

// EventSummon is posted when something outside NEAR asks for the search
// dialog: a global hotkey that has just brought NEAR's window to the front
// (see summon_windows.go, summon_other.go). It is a request, not a key: Ctrl+F sent to the
// window would mean "find" in the viewer, type into an input box, or be
// bound to something else altogether.
type EventSummon struct{ tcell.EventTime }

// summonSearch opens the search dialog over whatever is on screen. A search
// dialog that is already open is brought to the top instead of a second
// one being stacked: results go to the first search dialog in the stack,
// and a second one would never see its own.
func (a *App) summonSearch() {
	a.qsActive = false
	for _, d := range a.dialogs {
		if s, ok := d.(*SearchDialog); ok {
			a.lift(s)
			return
		}
	}
	a.showSearch()
}
