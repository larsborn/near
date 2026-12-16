//go:build windows

package main

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"golang.org/x/sys/windows"
)

// summonEventName is the named event of one NEAR process. The name carries
// the process id so that a hotkey tool can address exactly the instance
// whose window it has activated, with several of them running.
func summonEventName(pid uint32) string {
	return fmt.Sprintf(`Local\NEAR-search-%d`, pid)
}

// watchSummon creates this process's event and posts EventSummon each time
// it is signalled. All a signal can do is open the search dialog, so the
// event carries the default security: any program of the same user in this
// session may set it.
func watchSummon(s tcell.Screen) {
	name, err := windows.UTF16PtrFromString(summonEventName(windows.GetCurrentProcessId()))
	if err != nil {
		return
	}
	h, err := windows.CreateEvent(nil, 0, 0, name) // auto-reset, not signalled
	if h == 0 {
		return // no event, no summoning; NEAR works without it
	}
	_ = err // ERROR_ALREADY_EXISTS still comes with a usable handle
	go func() {
		defer guard()
		for {
			if r, err := windows.WaitForSingleObject(h, windows.INFINITE); err != nil || r != windows.WAIT_OBJECT_0 {
				return
			}
			ev := &EventSummon{}
			ev.SetEventNow()
			_ = s.PostEvent(ev) // dropped on a full queue: the hotkey is pressed again
		}
	}()
}
