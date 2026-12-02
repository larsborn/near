# Code review of 2026-12-02: bugs found, with suggested fixes

## What
A second read-through of the whole of NEAR (all non-test `.go` files) plus a review of the
three commits that fixed the first review's findings (`9196e17`, `1aaac0b`, `ec528b8`).
Nothing here has been fixed. The four items still open from the first review are in
`todo/code-review-findings-2026-11-28.md` and are not repeated.

How each finding was established:

- **confirmed** — a throwaway test reproduced it on Windows on 2026-12-02 (the tests were
  deleted again; the observed result is quoted).
- **read** — it follows from code that was read back after a reviewer reported it, but it
  was not run (needs Linux, a race, a real terminal or a real Recycle Bin).
- **reported** — a reviewer derived it from the code; nobody read it back. Check before
  fixing.

Delete an item when it is fixed; delete the file when it is empty. Fixes that involve a
choice (marked *decision*) need a `decisions/` record.

## A. Losing or damaging files, or acting on the wrong thing

12. **Leaving an archive or a search can leave the old listing under a new path** —
    read in part. `leaveArchive` (`zip.go:153`) and `leaveFind` clear the mode and set
    `t.Path` before `loadTab`; reported: when that read is abandoned with Esc in the
    slow-directory box, the entries stay, and an action on `docs` then means the real
    `<dir>\docs`. *Fix:* switch state only after the read succeeded, as `navigate` does.

## B. Crashes, hangs, stuck states

17. **Comparing two files that have little in common takes gigabytes** — confirmed.
    `myersDiff` (`compare.go:290`) keeps a full copy of `v` (2·(n+m)+2 ints) per round.
    Measured: 1000 × 1000 unrelated lines 62 MB, 3000 × 3000 563 MB; it grows with the
    square, so the 20,000 lines `diffMaxLines` allows come to about 25 GB. It runs in the
    event loop without an Esc check. *Fix:* keep only `v[-d..d]` per round, cap D and say
    "the files differ too much", and poll `a.progress`.

18. **Stopping the watcher while it is being started panics** — read. `StartWatch`
    publishes `ix.watcher` at `search.go:777` but sets `watchStop`/`watchDone` only at 809,
    after every watch is added. A `StopWatch` in between (quit, Ctrl+R, an overflow) finds
    a watcher and a nil channel and calls `close(nil)`. The window is a few calls on
    Windows and can be seconds with fsnotify (one watch per directory), exactly after the
    search dialog was first opened. *Fix:* create the channels before publishing.

21. **Find file with text opens anything** — reported (Linux/macOS). `matchContent`
    (`findfile.go:555-586`) opens every non-directory: a named pipe blocks for ever, a
    device is read endlessly, and Esc is only polled between files. Same gap as item 11 of
    the first review, in another place. *Fix:* skip what is not a regular file; poll
    inside a file.

22. **The viewer is slow on very long lines** — confirmed, smaller than reported.
    `wrapText` (`viewer.go:218`) calls `runewidth.Truncate` on the whole remainder each
    row. Measured: one 100 KB line 16 ms, 300 KB 146 ms per wrap (quadratic, so about
    1.6 s at 1 MB), and reported: a key press wraps about three times. *Fix:* measure only
    a window of the line, and wrap only the rows shown.

## C. The fixes of the first review that are incomplete

27. **Smaller ones in the same commits** — read or reported. `copyFile` now does
    `Chmod(perm|0o600)` on the temp file, which ignores the umask: a 0666 source becomes
    0666 where it was 0644 (Linux). Overwriting a destination that is a symbolic link now
    replaces the link instead of writing through it (not in the decision file).
    `decisions/copies-are-written-beside-the-destination.md` says the rename fails where
    truncating failed; on Windows it also fails where truncating worked (another program
    has the file open without delete sharing). `renameMany`'s rollback ignores its own
    errors. Closing the editor with Save, then "Save as UTF-8", saves but leaves the
    editor open. `.near-part-*` files left by a killed NEAR are never cleaned up.

## D. Wrong results

28. **A file saved repeatedly appears several times in the search results** —
    confirmed. A create is applied as remove + add; when the name is the last in its
    directory it gets the same ordinal back and the flat view gets a second entry that
    still verifies (`search.go` `apply`/`addNameLocked`, `flatindex.go` `appendEntries`).
    Observed: 3 further create events for one file → 4 identical results, total 4. Gone
    after the next compaction. *Fix:* do not append when name and ordinal are unchanged.

29. **`[abc]*.go` finds only names containing "abc"** — confirmed. `scanLiteral`
    (`flatindex.go:218`) takes the inside of a character class as literal text. Observed:
    `a.go`, `b.go`, `abc.go` exist, the query returns `abc.go` only. *Fix:* skip from `[`
    to its `]`.

33. **Compare folders** — read. A file and a directory of the same name are not marked
    (`compare.go:71`); names are matched exactly on Windows, so `Readme.txt` and
    `readme.txt` are both "missing"; with "by content", files of equal size and different
    time are marked newer without being compared. *decision* for the last one.

34. **The index and its configuration** — reported, none read back. The cache does not
    record `search_roots`/`search_exclude`, so changing them has no effect until Ctrl+R
    when the journal catch-up succeeds; `syncDirs` looks directories up case-sensitively
    while the journal returns the on-disk case, so a root typed in another case catches up
    nothing and says it did; `skipPath` also tests the directories *above* a root, so a
    root under an excluded name is built and then never updated; `addDirWatch` stops at
    the first unreadable directory and leaves everything sorted after it unwatched
    (Linux); the search dialog puts the cursor back on the first result whenever the index
    count changes; `RebuildAsync` checks `Building()` before it is set; a watcher read
    loop that ends on an error says nothing; `watchN` never goes down.

## E. Smaller
All reported, none read back unless said. `cd build && make` is taken whole as a path.
In a zip tab `cd`, "go to" and Tab completion resolve against the archive file instead of
`diskDir()`. Quit confirmed during a transfer does not stop a running command. `saveState`,
`menus.toml` and `shortcuts.toml` are written in place (an empty `menus.toml` after a
crash means no menus). The editor writes a file with mixed line endings as all CRLF and an
empty file as "\n". Deleting a menu item that points at a menu with its own key deletes
that menu. macOS "Get Info" escapes `"` but not `\` in the AppleScript. `ESC ( B` prints
"B" in the console. `runShell` echoes the command line with control characters as they
are. A move across volumes resets times when "Preserve timestamps" is off and drops the
hidden/read-only attributes; with "copy contents of links" it drops dangling links.
`isSubPath` is lexical (a link to the source passes, `..foo` does not). All archives share
one temp directory, and F3 extracts the whole entry first. Find follows link loops.
Tab completion does not understand quoted paths with spaces. Console selection counts
cells as runes. A pasted tab misplaces the cursor in the Commands box.

Checked and not reproduced: a plain Insert pasting into the command line.

## Suggested order
14, 15 and 16 first — one-line fixes for crashes anyone can hit. Then what loses data:
1, 2, 3, 6, and 5 once tried on a share. Then 4 (the placeholder pass), 10 and 11, the
three incomplete fixes (24–26), and 17–19.

## Acceptance
Each item either fixed with a test that fails without the fix, or consciously declined with
a `decisions/` record saying why.
