# Code review of 2026-11-28: bugs found, with suggested fixes

## What
A read-through of the whole of NEAR (all non-test `.go` files, ~16,000 lines) looking for
bugs. Nothing here has been fixed yet. Each finding says how it was established:
**confirmed** means a throwaway test reproduced it on Windows on 2026-11-28 (the tests were
deleted again); **read** means it follows from the code but was not run, usually because it
needs Linux, a race, or a real terminal.

Delete an item when it is fixed; delete the file when it is empty. Fixes that involve a
choice (marked *decision*) need a `decisions/` record.

## A. Losing or damaging the user's files

1. **Paths containing `$` are rewritten** — confirmed. `expandPath` (`config.go`) runs
   `os.ExpandEnv` and the `%VAR%` regexp, and `absPath` calls it on every path, including
   ones NEAR built itself. `navigate` calls `absPath`, so a directory named `cost$USD` or
   `$RECYCLE.BIN` cannot be entered ("cannot find …\cost"), and `doCopyOrMove` calls it on
   the destination: with the other panel in `…\in$BOX`, F5 wrote a file called `in` into the
   parent instead. *Fix:* expand only what the user typed (the input dialogs, `cd`, config
   values); give `navigate`, `doCopyOrMove` and friends a plain `filepath.Abs` for paths that
   come from a listing.

2. **A cancelled or failed overwrite deletes the file being overwritten** — confirmed.
   `copyFile` (`fsops.go`) opens the destination with `O_TRUNC` and removes it on error or
   Esc, so the old, complete file is gone and nothing replaces it. *Fix:* write to
   `<dst>.near-tmp-*` beside it and rename over the destination on success; remove only the
   temporary file on failure.

3. **Moving a directory onto an existing one with Overwrite deletes the destination tree** —
   confirmed. `moveTree` does `os.RemoveAll(dst)` first, so files that exist only in the
   destination are lost; a copy merges, a move does not. *Fix:* when both are directories,
   merge entry by entry (recurse) instead of removing; *decision* on what FAR does here.

4. **"Only newer" is decided once per directory** — confirmed. `transferQueue.run`
   (`transfers.go`) sets `flags.Overwrite = newerThan(j.src, j.dst)` per job; for a
   directory job that compares the two *directories'* times and then overwrites or skips
   every file below wholesale. An older source file replaced a newer destination file.
   *Fix:* carry the policy into `copyNode` and decide per file.

5. **Extracting from a zip overwrites without asking** — confirmed. `extractToDir`
   (`zip.go`) ignores the copy dialog's options (`func(dst string, _ copyOptions)` in
   `copyOrMove`) and `extractOne` does `os.Create(dst)`. *Fix:* collect conflicts and show
   the same "Destination exists" box as `doCopyOrMove`, honouring Skip / Only newer.

6. **The editor rewrites non-UTF-8 files** — confirmed. `newEditor` converts bytes to runes,
   so every invalid byte becomes U+FFFD, and saving — even untouched — writes that back:
   `caf\xe9` became `caf\xef\xbf\xbd`. A Windows-1252 or Latin-1 file is silently damaged.
   *Fix:* at load, if `!utf8.Valid(data)`, either refuse to edit (say why, F3 still works) or
   decode as Latin-1/CP1252 and remember to encode the same way on save. *decision.*

7. **A failed mass rename strands files under temporary names** — confirmed. `renameMany`
   (`fsops.go`) renames everything to `name.near-tmp-i-n` first; if a later rename in that
   phase fails it returns at once, leaving the earlier files with the temporary names, and a
   failure in the second phase leaves them too. *Fix:* on any failure, rename what was moved
   back to its original name before returning, and report what could not be restored.

8. **Rename on a case-sensitive filesystem can strand the file** — read (needs Linux).
   `renameCurrent` (`actions.go`) skips the clash check when `strings.EqualFold(name, old)`,
   meaning "only the case changed". On Linux `file.txt` → `FILE.txt` while a different
   `FILE.txt` exists passes the check, `renameMany` moves the file to a temp name, finds the
   target taken and leaves it as `file.txt.near-tmp-0-0`. *Fix:* use `sameFile(old, new)`
   instead of `EqualFold`; item 7's rollback covers the rest.

9. **Editor Ctrl+V leaves `\r` in the text on Windows** — confirmed. The clipboard holds
   CRLF; `Editor.HandleKey` passes `a.pasteText()` straight to `insert`, which splits on
   `\n` only (`pasteText(s)`, the asynchronous path, does normalise). Saved with CRLF line
   ends this becomes `\r\r\n`. *Fix:* normalise in one place, e.g. inside `Editor.insert`.

10. **Quitting during a transfer leaves a truncated destination** — read. `quit` cancels the
    pending transfers and sets `a.quit` at once; the process exits before the worker reaches
    `os.Remove(dst)`, so a partial file with the real name stays behind. *Fix:* wait for the
    worker to acknowledge the cancel (a done channel with a short timeout) before leaving
    `run`. Item 2's temp-file approach also makes the leftover recognisable.

11. **Copying a FIFO, socket or device hangs the transfer worker** — read (Linux).
    `copyNode`'s default branch calls `copyFile` on anything that is not a directory or
    symlink; opening a named pipe blocks forever and Esc is only checked between blocks.
    *Fix:* skip (and report) entries where `!info.Mode().IsRegular()`.

12. **Editor "Save as" overwrites an existing file without asking** — read
    (`Editor.HandleKey`, Shift+F2). *Fix:* confirm when the target exists and is not the
    file being edited. Related: `Editor.save` writes in place with `os.WriteFile`, so a
    failed write (disk full, share gone) destroys the old contents; write to a temp file and
    rename, as in item 2.

## B. Things that get stuck or go quietly wrong

13. **`progress()` and the slow-directory box throw events away** — confirmed for
    `progress`. Both loops (`actions.go` `progress`, `slowdir.go` `listDirFresh`) call
    `PollEvent` and discard everything that is not Esc. An `EventCommandDone` or
    `EventTransferDone` that arrives during a long delete, compare, find or slow directory
    read is lost: the console command stays "running" for ever (`a.running` is never
    cleared), a finished transfer never reloads the panels. Typed keys and resizes are
    dropped too. *Fix:* keep what is not a key and hand it to `handleEvent` afterwards (or
    re-post it), and only swallow keys.

14. **The Windows watcher deadlocks on a burst** — confirmed. `winWatcher.readLoop`
    (`watch_windows.go`) blocks in `w.events <- e` when the 4096-slot channel is full, and
    `Close` waits for it with `wg.Wait()`. `Index.StopWatch` stops the only reader of that
    channel *before* calling `Close`, so after a burst (the very situation that produces
    `fsOverflow` and a rebuild) `StopWatch` never returns: the rebuild goroutine hangs, the
    index is neither rebuilt nor watched until NEAR is restarted. *Fix:* give the watcher a
    `done` channel and `select` on it in every send; or have `Close` drain `events` while it
    waits.

15. **Saving the cache skips journal records the index never saw** — confirmed.
    `refreshJournals` (`search.go`) moves every stored journal position to "now" whenever the
    cache is dirty, on the assumption that the watcher applied everything meanwhile. After
    `Build` that is false: the watcher is stopped for the whole walk, `Build` stores the
    positions from *before* the walk precisely so the next catch-up replays that window, and
    the `saveCache` that follows overwrites them. Files created or deleted during a rebuild
    in directories already walked stay wrong until something else changes there. The same
    happens with `search_watch = false`. *Fix:* only refresh positions that were taken while
    a working watcher was running continuously since; simplest is a flag set by `StartWatch`
    success and cleared by `StopWatch`/`Build`.

16. **A search result arriving under another dialog freezes the search** — confirmed.
    `handleEvent` applies `EventSearchResult` only when the *top* dialog is the
    `SearchDialog`. With the context menu (or any box) open over it the event is dropped,
    `busy` stays true and every later keystroke only sets `pending`: "Searching…" for ever.
    *Fix:* look for the `SearchDialog` anywhere in `a.dialogs`.

17. **Console output: a character split across two reads is garbled** — confirmed.
    `Console.Feed` decodes each chunk on its own, so a UTF-8 sequence cut by a pipe read
    becomes U+FFFD twice (`grüße` → `gr��ße`). *Fix:* keep the trailing incomplete bytes
    (`!utf8.FullRune`) for the next `Feed`. Related, read only: on Windows `cmd` built-ins
    write in the console's OEM code page, which is not UTF-8 either — worth checking with
    `dir` in a folder with umlauts.

18. **A command whose child keeps the pipe open never finishes** — read. The reader
    goroutine in `runInConsole` waits for EOF on the pipe before calling `cmd.Wait()`. A
    background child that inherits stdout (`start program`, `prog &`) holds it open after
    the shell has exited; NEAR shows the command as running, and Ctrl+C's `taskkill /T` on
    the already-dead shell finds nothing. *Fix:* `cmd.Wait()` in its own goroutine; when it
    returns, give the reader a short grace period, then close the read end.

19. **Removing many directories holds the index write lock for seconds** — confirmed
    (measured). `Index.apply` loops over every directory in the index for every removed
    directory prefix: 3,000 removed directories against 300,000 indexed took 1.9 s with the
    lock held; the developer's index has 846,000 directories, so deleting a tree with 10,000
    directories is about a minute during which searching — and drawing the search dialog —
    blocks. *Fix:* reduce `prefixes` to the outermost ones first (sort, drop any prefix that
    has another as its prefix), which makes the common case a single pass. Also read:
    `addTreeLocked` walks the disk under the same lock, so renaming a very large directory
    freezes searches for the length of the walk — walk first, lock to merge.

20. **`F7` with `~/name` creates a directory literally called `~`** — confirmed. `makeDir`
    tests `filepath.IsAbs(expandPath(name))` but then uses the unexpanded `name`, so
    `os.MkdirAll("~/made")` runs relative to the process's working directory. *Fix:*
    `full := expandPath(name)` before the test. (Same shape worth checking wherever
    `IsAbs(expandPath(x))` is followed by a use of `x`.)

21. **Inside a zip, several actions use the archive file as if it were a directory** —
    confirmed for the first. `new_tab` opens a tab on `bundle.zip` and shows "cannot find the
    path"; read: `runCommandLine` and `run_command` pass `t.Path` as the working directory
    (the command fails to start — `queueTyped` already uses `diskDir()`), and
    `edit_external`/`edit_new` are not guarded by `inArchive`. *Fix:* use `t.diskDir()` for
    working directories, and for a new tab either carry the `zipState` over or open the
    archive's directory.

22. **Mouse selection in the console column copies the wrong text** — confirmed, and
    introduced on 2026-11-25 with the console-in-a-hidden-panel's-column change.
    `selectedConsoleText` (`console_select.go`) indexes the row's text with screen columns;
    the console used to start at column 0, now it can start at `conArea.x`. Selecting "ABC"
    returned "". *Fix:* subtract `a.conArea.x` from `x1`/`x2`. (Pre-existing and separate:
    it indexes runes by column, so wide characters shift the selection.)

23. **Editor Replace All and Find next skip a match that directly follows the previous
    one** — confirmed. `Editor.find` starts one character *after* the cursor, but the cursor
    already sits at the end of the last match: replacing `,` by `;` in `a,,b,,,c` gave
    `a;,b;,;c`, and "find next" for `aa` in `xaaaa` found only the first. *Fix:* search from
    the cursor, not cursor+1 (the `+ 1` in the `step == 0 && !backwards` case).

## C. Smaller

24. **Network listings stay stale after NEAR's own changes** — read. `dirCache.drop` exists
    for "a change made somewhere NEAR is not looking" but nothing calls it; a background
    copy into a network directory that is not on screen (or is in an inactive tab) leaves
    its cached listing wrong for up to `network_cache_minutes`. *Fix:* drop the destination
    directories in `transferDone`, and the affected directory in rename/mkdir/delete.

25. **Pasting into an input box does nothing where the clipboard is only reachable through
    the terminal** — read. `LineEdit` falls back to `screen.GetClipboard()`, but
    `handleEvent` delivers `EventClipboard` only to the `Editor` or the command line, so in
    any dialog the answer is dropped. *Fix:* route it to the focused edit control.

26. **Only the first key bound to `new_tab` works in the search dialog and the folder
    history** — read. They compare against `a.keyFor("new_tab")`, which returns the first
    binding only. *Fix:* test `a.keymap[name] == "new_tab"`, as is done for `context_menu`.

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

30. **Zip extraction reopens the archive for every file** — read. `extractOne` opens the
    zip and scans its directory once per extracted file, so extracting n files costs n
    opens and n² comparisons; noticeable from a few thousand files. *Fix:* open once in
    `extractToDir` and index `r.File` by cleaned name.

31. **Small ones** — read: `applyExpanded` never deletes its `near-list-*.txt` temp file;
    an answer typed into a `!?prompt!` is itself subject to `!` substitution because prompts
    are resolved before `expandApply`; `trashInto` writes `Path=` with `url.PathEscape`,
    which also escapes `/` (the spec wants the slashes kept) and uses the absolute path for
    `.Trash-<uid>` where the spec wants one relative to the mount; `mountTop` uses `os.Stat`
    where a symlink needs `Lstat`; `xdg-open`'s exit status is ignored, so "Opened x" is
    shown even when nothing handles the file.

## Suggested order
A1 (paths with `$`), A2, A3 and A7 first: they destroy or misplace files in ordinary use.
Then B13 and B14, which leave NEAR stuck. B22 is a one-line fix for a regression. The rest
by taste.

## Acceptance
Each item either fixed with a test that fails without the fix, or consciously declined with
a `decisions/` record saying why.
