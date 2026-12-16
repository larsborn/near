# A global hotkey asks for the search through a named event, not a sent key

Date: 2026-12-16
Status: accepted

## Decision
NEAR registers no global hotkey itself. On Windows every NEAR process creates the
auto-reset event `Local\NEAR-search-<pid>`; setting it posts `EventSummon`, which opens
the search dialog on top of whatever is on screen (nothing happens when the search
dialog already is the top one). `near -search` starts NEAR with the dialog open. The
hotkey itself (Ctrl+Alt+Space on the developer's machine) lives in the user's hotkey
tool — AutoHotkey, `NearSearch()` in `jarvis2025.ahk` — which activates the window, sets
the event of that window's process, and runs `near -search` when there is no window.

## Why
- The user's global hotkeys are all in one AutoHotkey script; that tool is also good at
  what a console program is bad at: taking the foreground and finding the window.
  `RegisterHotKey` inside NEAR would need a message loop, a config key, and a rule for
  which of several instances owns the combination.
- Sending Ctrl+F to the window is not the same request: in the viewer it is "find", in
  an input box it is dropped, and the user may bind it to something else. An event says
  what is meant, whatever has the keyboard.
- The pid in the name addresses the instance whose window was activated, so several
  NEARs do not all open their search.
- Keys sent to a NEAR that is still starting can be lost, hence the flag for the cold
  start.

## Consequences
- Any program of the same user in the session can open the search dialog of a NEAR.
  That is all the event can do, so it has the default security.
- A lost event (full tcell queue) is not retried; the hotkey is pressed again.
- A search opened over another dialog leaves that dialog underneath; Esc returns to it.
  A search that is already open somewhere in the stack is lifted to the top instead of a
  second one being opened (`App.lift`), and a transfer's progress box closes itself
  wherever it is in the stack (`App.remove`) — added 2026-12-16 after the review of that day.
- `ahk_exe near.exe` finds NEAR only in its own console window (conhost reports the
  console program as the window's process). Inside Windows Terminal the window belongs
  to the terminal and the script would start a second NEAR; not handled.
- Linux and macOS have `-search` only; `watchSummon` is a no-op there.

## Where
`summon.go` (`EventSummon`, `summonSearch`), `summon_windows.go` (`watchSummon`,
`summonEventName`), `summon_other.go`, `main.go` (`-search`, `watchSummon`),
`App.dispatch` in `app.go`, tests in `summon_test.go` and `summon_windows_test.go`,
README "The search on a global hotkey".
