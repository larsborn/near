# Moving a directory onto an existing one merges them; overwrite never clears first

Date: 2026-11-28
Status: accepted

## Decision
`moveTree` with Overwrite no longer removes what is in the way before moving.

- **Directory onto directory:** `mergeMove` moves the source's entries into the destination
  one by one — files replace files, directories merge in turn — and removes the source
  directory once it is empty. Whatever exists only in the destination stays. This is what a
  copy with Overwrite already did, and what FAR does.
- **File onto file:** the rename replaces the destination atomically; across devices the
  copy fallback writes beside it first
  (`copies-are-written-beside-the-destination.md`).
- **File onto directory, or directory onto file:** refused with an error. Neither can stand
  in for the other, and making room would mean deleting a tree.

`renameMany` got the matching treatment for batches: if an entry cannot be moved aside,
everything already moved aside gets its name back, and an entry whose new name turns out to
be taken returns to its old name instead of staying under a temporary one.

## Why
Found in a code review and reproduced. `moveTree` did `os.RemoveAll(dst)` when the
destination existed and Overwrite was chosen, so moving `d` onto an existing `d` deleted
every file that existed only in the destination — the user asked to overwrite clashes and
lost things that did not clash. And `renameMany` returned at the first failure, leaving the
files it had already handled called `name.near-tmp-0-0`.

Both are the same mistake: making an irreversible change first and hoping the rest works.

## Consequences
- A move onto an existing directory can now end half done if it fails part way: entries
  moved so far are in the destination, the rest still in the source. Nothing is lost, and
  repeating the move finishes it.
- A rename batch that fails changes nothing, except in the one case where an entry's old
  name has been taken by another entry of the same batch; then the temporary name stays and
  the error message names it.

## Where
`fsops.go` (`moveTree`, `mergeMove`, `renameMany`), `reviewfixes_test.go`
(`TestMoveOverwriteMergesDirectories`, `TestFailedRenameBatchIsUndone`).
