# Code review of 2026-11-28: bugs found, with suggested fixes

## What
**Status 2026-11-28:** everything that concerns Windows is fixed — 27 of the 31 findings and
the two halves of the 31st that applied there, each with a regression test
(`reviewfixes_test.go`, `reviewfixes2_test.go`, `reviewfixes3_test.go`,
`reviewfixes_windows_test.go`). What is listed below is what is left, and all of it needs a
Linux or macOS box: it either cannot happen on Windows or cannot be reproduced there. The
choices made along the way are in `decisions/` (`typed-paths-expand-listed-paths-do-not`,
`copies-are-written-beside-the-destination`, `move-overwrite-merges-directories`,
`only-newer-is-decided-per-file`, `zip-extraction-asks-like-a-copy`,
`editor-keeps-a-files-encoding`, `journal-positions-move-only-under-a-watcher`,
`console-command-ends-with-the-shell`, `crashes-give-the-terminal-back`). The numbers below
are the original ones.

A read-through of the whole of NEAR (all non-test `.go` files, ~16,000 lines) looking for
bugs. Nothing here has been fixed yet. Each finding says how it was established:
**confirmed** means a throwaway test reproduced it on Windows on 2026-11-28 (the tests were
deleted again); **read** means it follows from the code but was not run, usually because it
needs Linux, a race, or a real terminal.

Delete an item when it is fixed; delete the file when it is empty. Fixes that involve a
choice (marked *decision*) need a `decisions/` record.

## A. Losing or damaging the user's files

8. **Rename on a case-sensitive filesystem can strand the file** — read (needs Linux).
   `renameCurrent` (`actions.go`) skips the clash check when `strings.EqualFold(name, old)`,
   meaning "only the case changed". On Linux `file.txt` → `FILE.txt` while a different
   `FILE.txt` exists passes the check, `renameMany` moves the file to a temp name, finds the
   target taken and leaves it as `file.txt.near-tmp-0-0`. *Fix:* use `sameFile(old, new)`
   instead of `EqualFold`; item 7's rollback covers the rest.

11. **Copying a FIFO, socket or device hangs the transfer worker** — read (Linux).
    `copyNode`'s default branch calls `copyFile` on anything that is not a directory or
    symlink; opening a named pipe blocks forever and Esc is only checked between blocks.
    *Fix:* skip (and report) entries where `!info.Mode().IsRegular()`.


## C. Smaller

25. **Pasting into an input box does nothing where the clipboard is only reachable through
    the terminal** — read. `LineEdit` falls back to `screen.GetClipboard()`, but
    `handleEvent` delivers `EventClipboard` only to the `Editor` or the command line, so in
    any dialog the answer is dropped. *Fix:* route it to the focused edit control.

31. **Small ones, none of them on Windows** — read: `trashInto` (`trash_unix.go`) writes
    `Path=` with `url.PathEscape`, which also escapes `/` (the spec wants the slashes kept)
    and uses the absolute path for `.Trash-<uid>` where the spec wants one relative to the
    mount; `mountTop` uses `os.Stat` where a symlink needs `Lstat`; `xdg-open`'s exit status
    is ignored, so "Opened x" is shown even when nothing handles the file.

## Suggested order
8 first: it can leave a file under a temporary name. Then 11 (a hang), 25, and 31.

## Acceptance
Each item either fixed with a test that fails without the fix, or consciously declined with
a `decisions/` record saying why.
