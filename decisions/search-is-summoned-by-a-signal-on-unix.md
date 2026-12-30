# Outside Windows the search is summoned with SIGUSR1

Date: 2026-12-29
Status: accepted

## Decision
On Linux, macOS and FreeBSD a NEAR process posts `EventSummon` when it receives
`SIGUSR1`: `kill -USR1 <pid>` is there what setting `Local\NEAR-search-<pid>` is on
Windows (see `search-is-summoned-by-a-named-event.md`, which stays valid for Windows and
for the reasoning; only its last consequence, "`watchSummon` is a no-op there", no longer
holds). NEAR still registers no global hotkey: the desktop's hotkey runs a script that
activates the terminal window of a NEAR, signals that process, and starts
`near -search` in a new terminal when there is none.

## Why
- The user wanted Ctrl+Alt+Space to open the search on the Linux machine as it does on
  Windows, also when NEAR is already running.
- A signal needs no file, socket or name to clean up, addresses one process by its pid
  like the event's name does, and can be sent from any hotkey tool with `kill`.
- A sent Ctrl+F is not the same request, for the reasons in the Windows decision.
- SIGUSR1 has no other meaning for NEAR. Programs NEAR starts are not affected: a caught
  signal is reset to its default in the child on exec.

## Consequences
- Any process of the same user can open the search dialog of a NEAR; that is all the
  signal can do.
- A NEAR older than this change ignores SIGUSR1: the Go runtime catches every signal
  and takes no action on this one unless it was asked for. (Corrected 2026-12-30; this
  said such a NEAR is terminated. Measured: a NEAR signalled before its `signal.Notify`
  lives on.)
- What SIGUSR1 does end is a process in its first milliseconds, between exec and the
  runtime installing its handlers, whatever the version; that is before the screen is
  set up, so the terminal is not left in raw mode. NEAR cannot close that window. The
  README's script does: it signals only a process whose `SigCgt` in `/proc/<pid>/status`
  has the bit of signal 10. Hammered with signals from exec on, 5 of 6 starts died
  without that check and 0 of 12 with it. A signal that arrives after that and before
  `watchSummon` is lost, like one on a full queue.
- Finding the window is the script's job. The README's script signals the newest NEAR
  and takes its window from `WINDOWID` in the process environment, or, where the
  terminal does not export a real one (QTerminal sets `WINDOWID=0`), the window titled
  `NEAR`, a title the script's own launcher sets. With several NEARs in terminals
  without `WINDOWID` the activated window and the signalled process can differ; not
  handled. Nor is a NEAR inside tmux, over ssh or on Wayland.
- A lost event (full tcell queue) is not retried; the hotkey is pressed again.

## Where
`summon_other.go` (`watchSummon`, `summonSignal`), `summon.go`, test in
`summon_unix_test.go`, README "The search on a global hotkey (Linux, macOS, FreeBSD)".
