# The flat search view is compacted after enough changes, not after every change

Date: 2027-01-01
Status: accepted

## Decision
The flat view is rebuilt ("compacted") only once the names added and removed since it was
built (`Index.flatChurn`) reach `flatSlack(n)` = a thirty-second of the names it was built
with, at least 1024. The rebuild still starts 30 seconds after the change that made it due.
This replaces the last sentence of `instant-search-flat-index.md` ("compacted 30 seconds
after the last change").

`buildFlatIndex` leaves room for the same number of appended entries (at the average name
and path length), so the watcher's appends do not move the buffers before that.

## Why
Compaction is housekeeping, not correctness: appended entries are searched like built ones,
and entries that vanished fail the check against the map. But it builds a second view
beside the live one — 750 MB allocated on the user's 8.86 M-name index — and the rule "30 s
after a change" meant, on a whole-machine index where something always changes, doing that
about twice a minute for ever. Part of why the user saw NEAR at 2 GB (the larger part:
`index-cache-is-written-in-chunks.md`).

A view built exactly full had a second cost: the first appended entry made `append` move
every buffer to one a quarter larger — 126 MB copied, and the extra quarter kept — within
seconds of every build. The reserved room is about 3 % (14 MB on that index).

## Consequences
- Until the threshold, dead entries and appended ones stay in the view: at most 1/32 of
  it, which a query does not notice.
- An index that changes little may never be compacted during a session. That is fine.
- `flatCompactAfter` is a variable so that a test can shorten it.

## Where
`search.go` (`flatSlack`, `scheduleFlat`, `rebuildFlat`, `apply`), `flatindex.go`
(`buildFlatIndex`), `indexcache_test.go`, `memory_test.go`.
