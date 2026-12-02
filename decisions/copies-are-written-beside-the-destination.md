# A copy is written beside its destination and renamed when complete

Date: 2026-11-28
Status: accepted

## Decision
`copyFile` no longer writes into the destination. It creates `.near-part-<random>` in the
destination's directory, writes there, sets mode and (when asked) the modification time, and
only then renames it to the real name. On cancel or error the partial file is removed and
the destination — if there was one — is exactly as it was.

The temporary name deliberately does not contain the destination's name, which may already
be as long as the file system allows.

## Why
Found in a code review and reproduced: the destination was opened with `O_TRUNC` and removed
on Esc or on a failed write. Overwriting a file and then cancelling — or a share dropping
out half way — therefore destroyed the old, complete file and delivered no new one. For an
operation that asks "Overwrite?" first, losing both versions is the worst possible outcome.

## Consequences
- An overwrite needs room for both files until the rename.
- The destination is replaced rather than rewritten: hard links to the old file keep the old
  contents, and on Windows its ACLs and alternate data streams are those of a new file.
- A `.near-part-*` file is briefly visible in the panel and to the index while a copy runs.
  One that is found lying around is the remains of a copy that was killed — NEAR quitting
  mid-transfer, see the code review of 2026-11-28, item 10 (fixed since) — and can be deleted.
- The rename fails where truncating in place also failed (a read-only or locked destination
  on Windows); the error is reported and the partial file removed.

## Where
`fsops.go` (`copyFile`, `copyPartPrefix`), `reviewfixes_test.go`
(`TestCancelledOverwriteKeepsTheOldFile`).
