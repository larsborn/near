# Copies, moves and renames that would land on each other, or leave their directory, are refused

Date: 2026-12-02
Status: accepted

## Decision
- **Same-named search results.** F5/F6 on search results puts each one into the
  destination under its own name. When two of them have the same name, nothing is copied
  or moved and the status line names the two.
- **Mass rename** (Ctrl+F6) is refused on a search-results tab. Shift+F6 on one result
  still renames it in its own directory.
- **Links.** Copying a link over something makes the link beside it first and then renames
  it into place; a link never replaces a directory. Moving a link onto the file it points
  to is refused.
- **The same entry in another case** (`foo.txt` → `FOO.TXT` with F6) is a rename under
  every policy, not a conflict.
- **A move to another volume** is a copy followed by a delete, and keeps what a rename
  keeps: modification times, and links as links — whatever the copy dialog's boxes say.
- **Notes.** A notes file that cannot be read or parsed is never written by NEAR; the
  entries then lose track of their notes rather than everyone losing the file. Editing a
  note there reports the error. A note written on a search result goes into the notes of
  the result's own directory.
- **Pipes, sockets and devices** are not copied; the copy stops with an error naming them.

## Why
Second code review, 2026-12-02, each reproduced or read: moving `x/a.txt` and `y/a.txt`
with "Overwrite" left one file and no trace of the other; a rule that rewrote the whole
name moved search results into the directory the search started in; `RemoveAll` ran before
`Symlink`, which fails on Windows without the privilege; a notes file with a stray comma
was read as "no notes" and deleted by the next rename in that directory.

Refusing was chosen over inventing names (`a (2).txt`) or asking per pair: the user knows
which of the two they meant, NEAR does not.

## Consequences
To collect same-named results in one place they have to be copied in two goes, or renamed
first. Overwriting a destination that is itself a symbolic link replaces the link, not the
file it points to (this was already so since copies are written beside the destination).

## Where
`actions.go` (`doCopyOrMove`, `renameOver`, `editNote`), `rename.go` (`massRename`),
`fsops.go` (`copyNode`, `moveTree`, `mergeMove`, `sameEntry`, `insideItself`), `notes.go`
(`readNotes`, `renameNotes`), `review2_fsops_test.go`.
