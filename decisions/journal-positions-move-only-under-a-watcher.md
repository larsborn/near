# Saved journal positions only move forward while a watcher is covering the gap

Date: 2026-11-28
Status: accepted

## Decision
`Index.journalsLive` records whether a working watcher has applied every change since the
positions in `Index.journals` were taken. `refreshJournals` — which moves those positions to
"now" each time the cache is saved — does so only when that is true, a watcher is running
and it has no error.

- `Build` and `LoadCache` set it false: the positions are from before the walk, or from the
  last run, and nothing has been watching since.
- `CatchUp` sets it true when a watcher was already running while the journal was read (it
  is started first), because that watcher has everything after the new positions.
- `StopWatch` sets it false.

`RebuildAsync` now runs `CatchUp` after it restarts the watcher, so the stretch of the walk
is replayed from the positions taken before it and the index is exact, and live, afterwards.

## Why
Found in a code review and reproduced. `Build` deliberately stores the journal positions
from *before* the walk, "so changes made during the walk are replayed by the next catch-up".
But the `saveCache` that follows a build called `refreshJournals`, which overwrote them with
the current positions on the assumption that a watcher had applied everything in between —
and during a rebuild the watcher is stopped. Fifty files created after a build were skipped
for good: the saved position had moved past them and the index never saw them. The same
happened with `search_watch = false`.

## Consequences
- With `search_watch = false` the positions never advance during a session, so the next
  start's catch-up covers the whole previous session. That is more work, and correct.
- A rebuild ends with a catch-up, which on Windows costs a journal read and on other
  platforms returns at once (no journals there).

## Where
`search.go` (`journalsLive`, `refreshJournals`, `Build`, `LoadCache`, `CatchUp`,
`StopWatch`, `RebuildAsync`), `reviewfixes_windows_test.go`
(`TestJournalPositionsStandWithoutAWatcher`).
