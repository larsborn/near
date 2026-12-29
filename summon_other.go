//go:build !windows

package main

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/gdamore/tcell/v2"
)

// summonSignal asks a running NEAR for its search dialog: `kill -USR1 <pid>`
// is what setting the named event is on Windows. The pid addresses the one
// instance whose terminal window the hotkey has activated.
const summonSignal = syscall.SIGUSR1

// watchSummon posts EventSummon each time the process receives
// summonSignal. Only the same user (or root) can send it, and all it can do
// is open the search dialog.
func watchSummon(s tcell.Screen) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, summonSignal)
	go func() {
		defer guard()
		for range ch {
			ev := &EventSummon{}
			ev.SetEventNow()
			_ = s.PostEvent(ev) // dropped on a full queue: the hotkey is pressed again
		}
	}()
}
