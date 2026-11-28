# "Only newer" is decided for every file, never for a directory as a whole

Date: 2026-11-28
Status: accepted

## Decision
The copy dialog's "Only newer" policy is carried into the copy itself as
`copyFlags.OnlyNewer`, and `copyFlags.replaces(src, dst)` asks it of each file: an existing
file is replaced when the source file is newer, otherwise left. Directories are not compared
at all — two directories are merged and the rule is applied inside them.

For a move this means a directory can end up half moved on purpose: files that were not
newer stay in the source directory, which is then not removed (`mergeMove` steps over
`errDstExists`). With "Skip" a move still leaves an existing directory alone entirely, as
before.

## Why
Found in a code review and reproduced. `transferQueue.run` set
`flags.Overwrite = newerThan(job.src, job.dst)` once per job. For a directory that compared
the modification times of the two *directories* — which change when an entry is added or
removed, not when a file in them is edited — and then overwrote or skipped every file below
on that one answer. An older source file replaced a newer destination file, the opposite of
what the option says.

## Consequences
- Copying a tree with "Only newer" now does what a sync would: per file.
- A move with "Only newer" may leave files behind in the source; the status line counts the
  entry as done, and the files that stayed are the ones the destination had newer.

## Where
`fsops.go` (`copyFlags.OnlyNewer`, `replaces`, `errDstExists`, `copyNode`, `moveTree`,
`mergeMove`), `transfers.go` (`transferQueue.run`), `reviewfixes2_test.go`
(`TestOnlyNewerIsDecidedPerFile`).
