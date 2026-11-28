# A rename onto an existing name asks, in a box, and can overwrite

Date: 2026-11-28
Status: accepted (supersedes the no-Overwrite half of the first version of this file)

## Decision
`renameCurrent` (Shift+F6) will not quietly refuse a rename onto a name that is already
taken. It opens a box with the same comparison the copy flow's "Destination exists" box shows
— the destination's path, then the existing entry and the one being renamed with their sizes
and timestamps and how they differ (`conflictLines`,
`decisions/overwrite-box-compares-the-two-entries.md`):

```
…\2024\84777 - USt-Bescheid und Verspätungszuschlag 2024.pdf

  existing  13  2026-11-20 14:03
  new       29  2026-11-28 13:15   newer, larger

Overwrite moves the entry in the way to the Recycle Bin first.

                   [ OK ]  [ Overwrite ]
```

`OK` is the default button, so `Enter` and `Esc` both leave everything alone. Overwrite needs
`Right` (or `Tab`) first — and because both labels begin with "O", the first-letter shortcut
lands on `OK`, which is the harmless one. That collision is left as it is on purpose: the
destructive button should not be one keypress away.

`renameOver` does the work. `renameMany` is built never to clobber (it renames through a
temporary name and gives up rather than overwrite), so the entry in the way is removed first:
to the Recycle Bin when `delete_to_trash` is on, which is the default and makes an overwrite
recoverable, and permanently when the user has turned that off. The box says which of the two
will happen.

**A directory in the way is never offered for overwriting** — only `OK`. Replacing it would
mean deleting a whole tree, which is not what renaming a file means.

## Why
Reported in two steps. First, with a screenshot of two names differing by one letter: deleting
that letter collided with the other file, nothing happened, "but it also doesn't tell me at
all. Instead I want a dialog." It did tell — `setErr` put "… already exists" on the status
line — but one thin line at the bottom of a very wide terminal is easy to miss, and a silent
refusal is indistinguishable from the key not registering. Then: "add an Overwrite button,
default should be OK though."

The comparison is there because the question that follows is always "which of these two is
which?", and the box that answers it already existed.

Routing the overwrite through the Recycle Bin rather than letting `os.Rename` replace the
file follows NEAR's own stance that destroying a file should be recoverable (`F8` defaults to
the trash). It differs from the copy flow's Overwrite, which really does overwrite — the
difference is that a copy's target is usually about to be replaced by something the user
chose deliberately, whereas a rename clash is normally a typo.

## Consequences
- Renaming can now destroy a file. It takes four keys (`Shift+F6`, the name, `Right`,
  `Enter`), the box states what will happen to the old entry, and with the default settings
  the old entry is in the Recycle Bin afterwards.
- If trashing fails the rename does not happen and the error is reported, rather than falling
  back to a permanent delete.
- Changing only the case of a name (`file.txt` → `FILE.TXT`) is still allowed, since the
  check skips a destination that differs only in case.
- Mass rename (Ctrl+F6) is unchanged: it shows its clashes in the preview as it goes, so its
  refusal is already visible before Enter.

## Where
`actions.go` (`renameCurrent`, `renameOver`), `conflicts.go` (`conflictLines`, reused),
`renameconflict_test.go`, README "Rename".
