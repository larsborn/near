package main

import "github.com/gdamore/tcell/v2"

// crashScreen is the terminal to give back when a goroutine panics.
var crashScreen tcell.Screen

// guard is deferred first thing in every goroutine NEAR starts. A panic
// cannot be recovered from another goroutine, so main's own recover only
// covers the event loop; without this, a panic in the transfer worker, the
// index or a reader ended the process with the terminal still in raw mode
// on the alternate screen, and the trace written into that mess. The panic
// goes on after the terminal is restored: it is still a crash, just a
// readable one.
func guard() {
	if r := recover(); r != nil {
		if crashScreen != nil {
			crashScreen.Fini()
		}
		panic(r)
	}
}
