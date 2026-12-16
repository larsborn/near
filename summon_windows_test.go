//go:build windows

package main

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"golang.org/x/sys/windows"
)

// Another program opens the event by its name and sets it, as the global
// hotkey does; NEAR receives an EventSummon for it.
func TestSummonEventReachesTheScreen(t *testing.T) {
	s := tcell.NewSimulationScreen("")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	watchSummon(s)

	const eventModifyState = 0x0002
	name, _ := windows.UTF16PtrFromString(summonEventName(windows.GetCurrentProcessId()))
	h, err := windows.OpenEvent(eventModifyState, false, name)
	if err != nil {
		t.Fatalf("the summon event cannot be opened by name: %v", err)
	}
	defer windows.CloseHandle(h)
	if err := windows.SetEvent(h); err != nil {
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
		t.Fatal("no EventSummon after the event was set")
	}
}
