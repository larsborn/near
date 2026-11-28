# A rename onto an existing name explains itself in a box

Date: 2026-11-28
Status: accepted

## Decision
`renameCurrent` (Shift+F6) still refuses to rename onto a name that is already taken, but it
now says so in a message box instead of a one-line status message, and shows the same
comparison the copy flow's "Destination exists" box shows — the destination's path, then the
existing entry and the one being renamed with their sizes and timestamps and how they differ
(`conflictLines`, `decisions/overwrite-box-compares-the-two-entries.md`):

```
…\2024\84777 - USt-Bescheid und Verspätungszuschlag 2024.pdf

  existing  13  2026-11-20 14:03
  new       29  2026-11-28 13:15   newer, larger

That name is taken, so nothing was renamed.

                       [ OK ]
```

There is deliberately **no Overwrite button**. Renaming still cannot destroy a file.

## Why
Reported with a screenshot of two file names differing by one letter: deleting that letter
would have collided with the other file, the rename correctly did not happen, "but it also
doesn't tell me at all. Instead I want a dialog." It did tell — `setErr` put "… already
exists" on the status line — but a single thin line at the bottom of a very wide terminal is
easy to miss, and when the two names differ by one character a silent refusal is
indistinguishable from the key not registering.

The comparison is there because the question that follows is always "which of these two is
which?", and the box that answers it already exists.

Overwriting was considered and left out. The report said the refusal was *correct*
("This is correctly not done"), the request was only to be told; `renameMany` is built never
to clobber (it renames through a temporary name and gives up rather than overwrite); and an
Overwrite button would destroy a file with no trip through the Recycle Bin, unlike `F8`. If
it is wanted later it should go through the trash, which is a separate decision.

## Consequences
- An attempted rename onto a taken name now costs a keypress to dismiss. That is the point:
  it cannot be missed.
- Changing only the case of a name (`file.txt` → `FILE.TXT`) is still allowed, since the
  check skips a destination that differs only in case.
- Mass rename (Ctrl+F6) is unchanged: it shows its clashes in the preview as it goes, so its
  refusal is already visible before Enter.

## Where
`actions.go` (`renameCurrent`), `conflicts.go` (`conflictLines`, reused),
`renameconflict_test.go`.
