# The index cache belongs to the roots and exclusions it was built with

Date: 2026-12-02
Status: accepted

## Decision
The cache file records `search_roots` (expanded: `"*"` as the drives it stood for) and
`search_exclude`. `LoadCache` refuses a cache whose record differs from the current
configuration, and the index is rebuilt, as for a cache in an old format. A cache written
before this has no record and is rebuilt once.

Exclusions apply *inside* a root only: the root itself and the directories above it are
never tested, in the build, in watcher events and in the journal catch-up alike.

## Why
Second code review, 2026-12-02. With a usable change journal the cache was caught up
instead of rebuilt, whatever the configuration said by then: a root that had been removed
stayed in the results, a new exclusion had no effect, a widened root was never walked —
until Ctrl+R. And the walk that builds the index did not test the root against the
exclusions while the two update paths did, all the way up to the file system's top; a
root under an excluded name (`/run/media/…` with the default `/run`) was built once and
then never updated.

## Consequences
Changing `search_roots` or `search_exclude` costs one rebuild at the next search. A drive
letter that appears or disappears changes what `"*"` stands for, which is a rebuild too.

## Where
`search.go` (`indexCache`, `saveCache`, `LoadCache`, `skipPath`, `rootOf`, `excluded`),
`review2_index_test.go`.
