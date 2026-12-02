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

1. **Moving same-named search results with "Overwrite" loses all but one** — confirmed.
   On a Find tab `doCopyOrMove` (`actions.go:159`) sends every result to
   `dst/<base name>`, so `x/a.txt` and `y/a.txt` both become `out/a.txt`. Conflicts are
   only looked for on disk before anything runs. Observed: move of both with Overwrite →
   `out/a.txt` = "from y", both sources gone, the content of `x/a.txt` exists nowhere.
   With Ask/Skip the second is silently left behind and still counted as done.
   *Fix:* detect duplicate destinations among the jobs and refuse or ask. *decision*

2. **Any rename deletes the directory's notes file when it could not be read** —
   confirmed. `loadNotes` (`notes.go:13`) returns an empty map on a read or JSON error,
   `renameMany` (`fsops.go:374`) always saves, and `saveNotes` removes the file when the
   map is empty. Observed: a `.near-notes` with a trailing comma, then one rename in that
   directory → the notes file is gone. A file momentarily locked does the same.
   *Fix:* `loadNotes` returns the error; save only when a note actually moved.

3. **Swapping or chaining names in one batch loses notes** — confirmed. The loop at
   `fsops.go:369` moves notes pair by pair in one map. Observed: notes `{a, b}`, rename
   a→b and b→a → `{a: "note A"}`; b's note is lost. *Fix:* build the new map from a
   snapshot of the old one.

4. **A file name can run a command: placeholders are expanded inside inserted names** —
   confirmed for the string, not executed. `insertIntoCmd` (`cmdline.go:52`) quotes the
   name, then `runCommandLine` (`cmdline.go:98`) runs `expandPlaceholders` over the whole
   line, and its `strings.Replacer` (`commands.go:44`) also replaces `{file}` *inside* the
   name. Observed with a file called `{file}&calc.exe`: the command line shows
   `type "{file}&calc.exe"`, what is run is `type ""{file}&calc.exe"&calc.exe"` — the `&`
   is outside the quotes. On Unix `{file}$(cmd)` does the same. The same re-expansion
   happens to names put in by `!&` in Apply command (`applycmd.go:206`) and menu commands
   (`usermenu.go:521`), and by `queueTyped` (`console.go:622`). The name has to come from
   somewhere hostile (an archive, a download) and the user has to use it in a command.
   Related, read: `insertIntoCmd`'s list of characters that trigger quoting lacks the
   backtick, newline, `%`, `^`, `~`, `#`, `!`, `,`, `;` and `=`; Windows `shQuote` does
   not handle a trailing backslash (`{dir}` on a drive root gives `"C:\"`, which programs
   parse as an escaped quote — the string is confirmed, the consequence read) nor `%VAR%`.
   *Fix:* expand FAR symbols and `{}` placeholders in one pass over the *template* only,
   never over substituted text; quote on an allow-list instead of a deny-list.

5. **Delete can destroy for good while saying "Moved to the Recycle Bin"** — read, not
   tried. `trashPaths` (`trash_windows.go:62`) passes `FOF_ALLOWUNDO | FOF_NOCONFIRMATION`.
   Microsoft documents that on a volume without a Recycle Bin (network shares, many
   removable drives, bin disabled, item larger than the bin) the shell then deletes
   permanently without asking; `FOF_WANTNUKEWARNING`, which exists for this and is
   declared as `fofWantNukeWarning` but never used, is not set. `stillThere` then finds
   the entry gone and NEAR reports success. `decisions/deletes-are-verified-not-trusted.md`
   covers only the opposite failure. Needs a test on a real share first. *Fix:* find out
   beforehand whether the volume has a bin (`SHQueryRecycleBin`) and ask for a permanent
   delete if not. *decision*

6. **Mass rename on a Find tab moves files out of their directories** — confirmed for
   the computed pair. `massRename` (`rename.go:44`) uses `t.Path` as the directory and the
   result's relative path as the old name. With a template and no Find pattern the new
   name has no separator, so nothing is flagged. Observed: `gamma\inner\deep.md` with
   replace `doc{n}` → pair `{Old: gamma\inner\deep.md, New: doc1.md}`, no error, i.e. the
   file is moved into the search root. `renameCurrent` and `copyAsCurrent` already split
   the name. *Fix:* rename within each entry's own directory, or refuse on a Find tab.

7. **Replacing something with a symbolic link removes it first** — read.
   `copyNode` (`fsops.go:89-97`) runs `os.RemoveAll(dst)` and then `os.Symlink`. If the
   link cannot be made (Windows without the privilege or developer mode) the destination
   is gone and nothing replaced it; if `dst` is a real directory the whole tree is
   removed, which `decisions/move-overwrite-merges-directories.md` rules out for moves.
   *Fix:* make the link under a temporary name and rename it over; refuse a directory.

8. **Moving a link onto the file it points to destroys the file** — read.
   `moveTree` (`fsops.go:207`) uses `sameFile`, which follows links, and then renames:
   `L -> F` moved onto `F` with Overwrite replaces `F` by a link to itself.
   *Fix:* compare with `Lstat`.

9. **Rename with Overwrite and the trash off deletes before it knows the rename works**
   — read. `renameOver` (`actions.go:311`) removes the entry in the way, then calls
   `renameMany`; if that fails (source locked, name too long) the old file is gone and
   nothing has its name. *Fix:* `os.Rename` over a file replaces it atomically.

10. **Ctrl+U with one panel hidden makes the invisible panel the active one** —
    confirmed. `swap_panels` (`app.go:1090`) swaps the panels and flips `a.active`, but
    `a.hidden` is per slot. Observed after hiding the right panel and swapping:
    `active=1 hidden=[false true]`. F5/F6/F8 and the cursor keys then act on a panel that
    is not on screen. *Fix:* apply `togglePanel`'s invariant after the swap.

11. **In the console view keys still reach the hidden panels** — confirmed.
    `decisions/console-view-semantics.md` says "nothing reaches the hidden panels" and the
    comment at `app.go:471` repeats it, but only a few keys are handled there; the rest
    fall through to the keymap. Observed with `hideAll`: Esc on an empty line moved the
    panel from `alpha` to its parent; F8 opened the delete confirmation for an entry that
    is not visible. Unbound Alt+letter starts a quick search there the same way (read).
    *Fix:* in the console view, let only an explicit list of actions through. *decision*

12. **Leaving an archive or a search can leave the old listing under a new path** —
    read in part. `leaveArchive` (`zip.go:153`) and `leaveFind` clear the mode and set
    `t.Path` before `loadTab`; reported: when that read is abandoned with Esc in the
    slow-directory box, the entries stay, and an action on `docs` then means the real
    `<dir>\docs`. *Fix:* switch state only after the read succeeded, as `navigate` does.

13. **The editor saves over a read-only file on Linux and macOS** — read.
    `writeFileSafely` (`editor.go:194`) renames a temp file over the target, which needs
    write permission on the directory only: a `chmod 444` file is replaced without a word,
    and a file owned by someone else changes owner. On Windows the rename is refused.
    `decisions/editor-keeps-a-files-encoding.md` lists hard links and ACLs, not this.
    *Fix:* check the target is writable first; write in place when the owner differs.

## B. Crashes, hangs, stuck states

14. **End in an empty menu crashes NEAR** — confirmed: `index out of range [-1]`.
    `ListDialog` End (`dialogs.go:616`) sets `Cursor = len(Items)-1`; `move` returns early
    on an empty list and `Draw` indexes `Items[-1]`. Reachable through the user menu:
    Ins → "Insert menu" makes an empty submenu; so does deleting a menu's last item.
    *Fix:* clamp to 0 and guard `Draw`.

15. **Ctrl+Up in the editor, then typing, crashes NEAR** — confirmed:
    `slice bounds out of range [:40] with capacity 0`. The Ctrl+Up branch
    (`editor.go:700`) moves the cursor up a row when it scrolls off the bottom without
    clamping the column (Ctrl+Down does). Cursor at the end of a long line on the last
    visible row, shorter line above, Ctrl+Up, any character. Unsaved text is lost.
    *Fix:* `e.clampCursor()` in that branch.

16. **"Replace all" with a replacement that still matches runs a million times** —
    confirmed. The wrap test in `replaceLoop` (`editor.go:580`) is `c1 < lastCol`, and a
    replacement of the same length puts the wrapped match exactly at `lastCol`. Observed:
    one "foo" in the file, replace with "Foo" (search is case-insensitive), All → status
    "Replaced 1000001 occurrences", 1,000,001 undo records. *Fix:* stop when the search
    comes back to the first replaced position, or count the matches up front.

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

19. **A "finished" event can be dropped, and then NEAR waits for ever** — read.
    `Screen.PostEvent` does not block; it returns `ErrEventQFull` when the queue (256
    events with the terminfo screen) is full, and every caller ignores that
    (`console.go:513`, `transfers.go:180`, `search.go:373`). While the loop is not polling
    — an external editor or Shift+Enter program via `runShell`, a long delete or compare —
    a background copy posts progress every 80 ms and fills it in about 20 s. A lost
    `EventCommandDone` leaves `a.running` set: every later command is refused with "a
    command is still running" until NEAR is restarted. A lost `EventTransferDone` hides a
    failed copy's error. *Fix:* post the "done" events with `PostEventWait`.

20. **A queued command that cannot start strands the ones behind it** — read.
    `runInConsole` returns on a `cmd.Start` error (`console.go:459-465`) without posting a
    done event; reported: the rest of `cmdQueue` then stays queued, the panels are not
    restored, and the stale commands run after some later, unrelated command.
    *Fix:* on a start failure go on to the next command or clear the queue.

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

23. **Every edit copies the slice of all following lines** — reported. `edit`
    (`editor.go:280`) allocates `rest` on each change, so "Replace all" is quadratic in
    lines × matches and typing at the top of a very large file is sluggish.

## C. The fixes of the first review that are incomplete

24. **Console output: a UTF-8 character split across two reads garbles the second read**
    (first review's item 17) — confirmed. `utf8Text` (`console_windows.go:80`) allows an
    incomplete character at the *end* of a read only; the next read starts with
    continuation bytes, is not valid UTF-8, and is decoded as code page 437/850 in full.
    Observed for "grüße schön" split after the first byte of "ü":
    `"gr\xc3╝├ƒe sch├╢n\n"`. The regression test checks only the first half. *Fix:* keep
    the incomplete tail in the reader and prepend it before deciding.

25. **Editor: a file with a BOM and one invalid byte cannot be saved as it was** (item
    6) — confirmed. `text()` (`editor.go:114`) puts the BOM into the string, and
    `encode1252` has no byte for U+FEFF. Observed: `encoded()` fails with
    `'\ufeff' cannot be written in Windows-1252` on an unchanged file, so F2 always asks,
    and "Save as UTF-8" rewrites every accented byte — the damage the fix was to prevent.
    *Fix:* write the BOM bytes outside the encoding step.

26. **"Only newer" moves fail on nested directories** (items 3/4) — confirmed.
    `mergeMove` (`fsops.go:241`) returns nil when files stayed behind, so its caller does
    not know and tries to remove a directory that still has them. Observed:
    `remove …\s\d: The directory is not empty`; the transfer stops there and the remaining
    entries are not attempted. Nothing is lost. The test uses a flat directory.
    *Fix:* report "something stayed" upwards.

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

30. **F6 to the same name in another case says "exists"** — confirmed on Windows.
    `moveTree` (`fsops.go:204`) returns "exists" before it looks at `sameFile`. Observed:
    `foo.txt` → `FOO.TXT`: `FOO.TXT exists`. *Fix:* test `sameFile` first.

31. **Output that arrives within 30 ms of the last redraw is not shown** — read. The
    reader (`console.go:490`) drops the redraw event when one was posted less than 30 ms
    ago and never makes up for it, and the loop has no timer: a prompt printed right after
    a burst ("Stage this hunk?") stays invisible until a key is pressed. *Fix:* a trailing
    post from a timer.

32. **Errors and messages are invisible while the editor is open** — confirmed. The
    editor covers the status row. Observed: `setErr` with the editor open → the text is
    nowhere on screen. A failed F2 (full disk, read-only) therefore looks like nothing
    happened, as does "not found". *Fix:* show `a.status` in the editor's own frame.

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

35. **Notes on a Find tab go to the wrong file** — reported. `editNote` stores under the
    relative path in the search root's notes file, where it is never shown; deleting a
    result leaves its real note behind. `editNote` also leaves a cached network listing
    stale.

36. **Which action a doubly bound key runs changes from start to start** — reported.
    `buildKeymap` (`app.go:167`) ranges over a map; a user binding that collides with a
    default wins or loses at random.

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
