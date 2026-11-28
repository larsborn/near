# Code review of 2026-11-28: bugs found, with suggested fixes

## What
**Status 2026-11-28:** 22 of the 31 findings are fixed, each with a regression test
(`reviewfixes_test.go`, `reviewfixes2_test.go`, `reviewfixes_windows_test.go`), and are no
longer listed: 1-7, 9, 12-17, 19-24, 26 and 30. The choices made along the way are in
`decisions/`: `typed-paths-expand-listed-paths-do-not.md`,
`copies-are-written-beside-the-destination.md`, `move-overwrite-merges-directories.md`,
`only-newer-is-decided-per-file.md`, `zip-extraction-asks-like-a-copy.md`,
`editor-keeps-a-files-encoding.md` and `journal-positions-move-only-under-a-watcher.md`.
The numbers below are the original ones.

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

10. **Quitting during a transfer leaves a partial copy behind** — read. `quit` cancels the
    pending transfers and sets `a.quit` at once; the process exits before the worker has
    cleaned up. Since 2026-11-28 the leftover is a `.near-part-*` file beside the
    destination rather than a truncated file under the real name, so it is recognisable and
    the old destination is intact — but it is still litter. *Fix:* wait for the worker to
    acknowledge the cancel (a done channel with a short timeout) before leaving `run`.

11. **Copying a FIFO, socket or device hangs the transfer worker** — read (Linux).
    `copyNode`'s default branch calls `copyFile` on anything that is not a directory or
    symlink; opening a named pipe blocks forever and Esc is only checked between blocks.
    *Fix:* skip (and report) entries where `!info.Mode().IsRegular()`.

## B. Things that get stuck or go quietly wrong

18. **A command whose child keeps the pipe open never finishes** — read. The reader
    goroutine in `runInConsole` waits for EOF on the pipe before calling `cmd.Wait()`. A
    background child that inherits stdout (`start program`, `prog &`) holds it open after
    the shell has exited; NEAR shows the command as running, and Ctrl+C's `taskkill /T` on
    the already-dead shell finds nothing. *Fix:* `cmd.Wait()` in its own goroutine; when it
    returns, give the reader a short grace period, then close the read end.

## C. Smaller

25. **Pasting into an input box does nothing where the clipboard is only reachable through
    the terminal** — read. `LineEdit` falls back to `screen.GetClipboard()`, but
    `handleEvent` delivers `EventClipboard` only to the `Editor` or the command line, so in
    any dialog the answer is dropped. *Fix:* route it to the focused edit control.

27. **Session and history are only written on a clean quit** — read. `saveSession` runs at
    the end of `run`; a closed terminal window, a crash or a kill loses the command history
    and tabs of the whole session. *Fix:* also save after a command is added to the history
    (cheap) or on a timer. Related: a panic in a background goroutine does not restore the
    terminal — only `main`'s goroutine has the `recover` that calls `screen.Fini()`.

28. **`wrapLine` loops for ever at width 1 with a wide character** — read. With `w == 1` a
    double-width rune never fits; the "does not fit" branch appends an empty row and
    retries without end, growing memory. Needs a one-column console area, so unlikely, but
    it is a hang rather than a glitch. *Fix:* when the row is already empty, emit the rune
    anyway.

29. **`LineEdit.Draw` assumes one cell per character** — read. It places character `i` at
    column `x+i-off`, so CJK and other double-width text overlaps and the cursor is
    misplaced. `TextArea` and the editor use `runewidth`. *Fix:* accumulate display width as
    `Editor.Draw` does.

31. **Small ones** — read: `applyExpanded` never deletes its `near-list-*.txt` temp file;
    an answer typed into a `!?prompt!` is itself subject to `!` substitution because prompts
    are resolved before `expandApply`; `trashInto` writes `Path=` with `url.PathEscape`,
    which also escapes `/` (the spec wants the slashes kept) and uses the absolute path for
    `.Trash-<uid>` where the spec wants one relative to the mount; `mountTop` uses `os.Stat`
    where a symlink needs `Lstat`; `xdg-open`'s exit status is ignored, so "Opened x" is
    shown even when nothing handles the file.

## Suggested order
None of what is left destroys files in ordinary use on Windows. 8 and 11 matter on Linux
(a rename that strands a file on a case-sensitive file system, a copy that hangs on a named
pipe) and need a Linux box to reproduce. 18 (a command whose child keeps the pipe open) and
10 (litter after quitting mid-transfer) are the most visible of the rest.

## Acceptance
Each item either fixed with a test that fails without the fix, or consciously declined with
a `decisions/` record saying why.
