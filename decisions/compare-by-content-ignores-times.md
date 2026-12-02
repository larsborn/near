# Compare folders: by content the bytes decide, and a file comparison has a size limit

Date: 2026-12-02
Status: accepted

## Decision
**Compare folders.** Names are matched the way the file system matches them (case does not
count on Windows and macOS). A file on one side and a directory of the same name on the
other are both marked. Files of different size are both marked. Then:

- *by size and time*: the newer of two files of equal size is marked;
- *by content*: files of equal size are read and marked when their bytes differ. Their
  modification times play no part.

**Compare files** aligns two files line by line only if they differ in at most 4000 lines
(`diffMaxD`), after their common start and end have been set aside. Beyond that the rest
is shown as removed on the left and added on the right, and the bottom row says so.

## Why
Second code review, 2026-12-02. With "by content", two identical files unpacked at
different moments were marked "newer" and never read, because the time test came first —
the opposite of what was asked for. The line comparison kept a full row of numbers for
every round of Myers' algorithm: measured 563 MB for two unrelated files of 3000 lines,
which makes about 25 GB for the 20,000 lines the viewer allows, in the event loop, with no
way to stop it.

## Consequences
The limit costs at most 64 MB. Two versions of one file that share less than their start
and end and differ in more than 4000 lines get a coarse comparison instead of a slow one.

## Where
`compare.go` (`compareDirs`, `myersDiffMax`, `myersMiddle`, `diffRowsExact`),
`review2_compare_test.go`.
