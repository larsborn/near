# A crash gives the terminal back, and little is lost with it

Date: 2026-11-28
Status: accepted

## Decision
- **Every goroutine that does NEAR's own work begins with `defer guard()`** (`crash.go`):
  the transfer worker, the index's loaders, builders and watchers, the console's reader and
  waiter, the search, the slow directory read and the key and interrupt watchers. On a panic
  it restores the terminal through `crashScreen.Fini()` and lets the panic continue. (The
  one-line goroutines that only wait for a child process to exit have nothing to panic in.)
- **The session is saved along the way**: after every command added to the history, once a
  minute while events arrive (`sessionSaveEvery`), when the terminal goes away, and — best
  effort — when the event loop itself panics.
- **Quitting with transfers running waits** for the worker to notice the cancel and clean up
  (`transferQueue.waitIdle`, at most 5 s) before the process ends.

## Why
Found in a code review. `main` recovers a panic only on its own goroutine; Go cannot recover
one goroutine's panic from another. A panic in the transfer worker, the index or a reader
therefore ended the process with the terminal in raw mode on the alternate screen, and the
stack trace written into that. On Windows the console is then unusable until it is reset.

The session — command history, directory history, open tabs — was written only at the end
of `run`, so a closed window, a kill or any crash lost all of it since start-up.

Leaving at once after cancelling a transfer ended the process while the worker was still
writing, so a `.near-part-*` file stayed behind (before copies were written beside the
destination, a truncated file under the real name).

## Consequences
- A new goroutine needs `defer guard()` as its first line; nothing enforces that.
- A panic is still a crash. The trace is readable, and the history is on disk.
- `state.json` is written after every command. It is small, and it is the config
  directory, which is local.
- Quitting during a transfer on a slow share can take up to five seconds; after that NEAR
  leaves anyway.

## Where
`crash.go` (`guard`, `crashScreen`), the goroutines listed above, `main.go`,
`app.go` (`run`, `saveSession`, `sessionSaveEvery`, the `quit` action), `cmdline.go`
(`addHistory`), `transfers.go` (`waitIdle`), `reviewfixes3_test.go`.
