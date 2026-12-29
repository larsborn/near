//go:build !windows

package main

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Another program sends the signal to the process, as the global hotkey
// does with `kill -USR1 <pid>`; NEAR receives an EventSummon for it.
func TestSummonSignalReachesTheScreen(t *testing.T) {
	s := tcell.NewSimulationScreen("")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	watchSummon(s)

	if err := syscall.Kill(os.Getpid(), summonSignal); err != nil {
		t.Fatal(err)
	}

	got := make(chan bool, 1)
	go func() {
		for {
			switch s.PollEvent().(type) {
			case *EventSummon:
				got <- true
				return
			case nil:
				return
			}
		}
	}()
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("no EventSummon after the signal was sent")
	}
}
