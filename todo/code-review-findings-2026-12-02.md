# Code review of 2026-12-02: what is left

## What
A second read-through of the whole of NEAR on 2026-12-02 found 36 numbered bugs and a list
of smaller ones. The numbered ones are fixed, each with a regression test
(`review2_*_test.go`), and so is what was left of the first review of 2026-11-28 (its todo
file is deleted). The choices made are in `decisions/`:
`a-read-only-file-is-not-saved-over`, `entries-that-would-collide-are-refused`,
`no-recycle-bin-means-a-permanent-delete-that-asks`,
`file-names-are-never-expanded-as-templates`,
`console-view-lets-only-panel-free-actions-through`, `compare-by-content-ignores-times`,
`index-cache-belongs-to-its-roots`.

Below is what was **not** done. Almost all of it was *reported* by a reviewer reading the
code and never read back or reproduced, so each item needs checking before it is believed.
Delete an item when it is fixed or shown to be wrong; delete the file when it is empty.

## Verified only by CI, not by hand
- The Linux/macOS-only fixes were written on Windows. Their tests
  (`review2_unix_test.go`: pipes not read, case-only rename clash, `.trashinfo` path, umask
  of a copy, Find not following a link to its parent; and the symlink test in
  `review2_fsops_test.go`, skipped on Windows without the privilege) passed on the ubuntu
  and macos runners for commit `98076d3` on 2026-12-02 — the first run green on all three
  systems since 2026-11-28. Nobody has used these paths on a real Linux or macOS desktop.
- `xdg-open` failing fast is now reported (`platform_other.go`, 400 ms wait) — no test,
  not tried. macOS "Get Info" escaping: the 2026-12-02 fix was a no-op (backslash replaced
  by itself); fixed on 2026-12-16 with `TestAppleScriptString` (run in WSL Ubuntu), still
  never tried on a Mac.

## Still open: can lose or expose something
- **Recycle Bin switched off, or an entry larger than the bin** (Windows, local disk):
  F8 still deletes permanently and says "Moved to the Recycle Bin". Network and removable
  drives are handled (`decisions/no-recycle-bin-means-a-permanent-delete-that-asks.md`,
  which also says why `FOF_WANTNUKEWARNING` and `SHQueryRecycleBinW` were not used).
- **cmd expands `%NAME%` inside quotes**, so a file called `%PATH%.txt` is not passed as
  its name (`shQuote`, Windows). A name starting with `-` is taken as an option by the
  program that gets it; quoting does not help, `./` in front would.
- **A move to another volume loses the Windows hidden / read-only attributes** — `copyFile`
  copies contents, mode and time only (`fsops.go`).
- **Copying with "copy contents of symbolic links"** through a link that points at a
  directory above itself recurses until the path is too long (`copyNode`, Deref).
- **Extracting a zip on Windows**: an entry name with `:` writes an alternate data stream,
  reserved names (`con`, `nul.txt`) and trailing dots are not refused, and a junction that
  already exists inside the destination lets an entry be written outside it (`zip.go`
  `extractPlan`, `underAnyRoot` is lexical).
- **`.near-part-*` files** left by a NEAR that was killed in the middle of a copy are never
  removed.

## Still open: stuck or slow
- **A watcher read loop that ends on an error says nothing** (`watch_windows.go`
  `readLoop`): the index goes on saying "watching" for a root that is no longer watched.
- **New directories are walked before their watch is added** (fsnotify backend,
  `Index.apply`): files created in between are missed until the next rebuild. `watchN`
  never goes down, so directory churn uses up `search_watch_max_dirs`.
- **Long read locks stall the UI**: `rebuildFlat` and the gob encode in `saveCache` hold
  the index's read lock for seconds on a large index; a watcher batch waiting for the
  write lock then blocks the search dialog's `Count()`.
- **Opening the folder or view history** stats every entry in the event loop; entries on a
  share that is offline can take seconds each (`history.go`).
- **A viewer line longer than one screen** cannot be scrolled within in wrap mode; `n`
  lowercases the whole file twice; Right scrolls without end (`viewer.go`).
- **The console keeps one unfinished line without limit** and appends to it rune by rune
  (`console.go` `partial`); a program that writes megabytes without a line break is slow.
- **Writing to a command's stdin** happens in the event loop and blocks once the pipe is
  full and the command does not read (`sendStdin`).
- **F3 on a zip entry** extracts the whole entry first, without progress or limit; all
  archives share one temporary directory, so two entries of the same inner path from two
  archives overwrite each other.

## Still open: wrong results
- **Find file, text, ignoring case**: `bytes.ToLower` turns every invalid UTF-8 byte into
  U+FFFD, so non-ASCII text is never found in Windows-1252 or binary files
  (`findfile.go` `contains`).
- **The editor writes a file with mixed line endings as all CRLF** (`crlf` is one flag).
  *decision*: majority, or per line.
- **Editor**: search offsets are taken from the original line and applied to the
  lowercased one (wrong after İ, K, Å); the remembered column for Up/Down is a rune index,
  not a screen column; combining marks are not drawn (`a.print` skips zero-width runes); a
  tab misplaces the cursor in the Commands box (`textarea.go`).
- **Search index**: a path term such as `c:/boot.ini` does not match entries directly in a
  drive root (`c://` in `lowBuf`); a result event from a search dialog that was closed can
  be taken by the next one opened.
- **Slow directories**: a read that was abandoned still stores its listing when it
  finishes and can replace a newer one (`slowdir.go` `put`); Alt+Left onto a directory
  whose read is abandoned moves the history pointer anyway (`goBackForward`); the button
  release swallowed by the slow-directory box leaves `lastButtons` set, so the next click
  is ignored (`mouse.go`).
- **Tab completion** does not understand a quoted path with spaces that is still being
  typed (`complete.go` takes the token after the last space).
- **Console**: selecting a row with wide characters copies the wrong span
  (`console_select.go` counts cells as runes); `Console.scroll` is read without the lock;
  `runShell` echoes the command line with control characters as they are.
- **Windows shell integration**: the Menu-key poller also matches NEAR's parent processes
  (`menukey_windows.go`); `comCall` passes stack addresses as `uintptr`
  (`shellmenu_windows.go`); the `-open` helper calls ShellExecute without COM initialised;
  `drives_windows.go` remembers "local" for a letter that is mapped to a share later.
- **Linux desktop menu**: `.desktop` `Exec` lines are split on spaces
  (`shellmenu_other.go`).
- **Menus**: a list file (`!@!`) can be removed while a detached menu
  command still reads it (`dropListFiles`); "Insert menu" with the hot key `--` makes a
  separator and an orphan menu.
- **Start and stop**: SIGTERM and SIGHUP are not handled on Unix (terminal left in raw
  mode, up to a minute of history lost); when the terminal goes away `run` returns without
  `index.Close()`; a session whose tabs partly no longer exist restores the wrong active
  tab; `readClipboard` scans for the terminating NUL without a bound
  (`clipboard_windows.go`).
- **`decisions/copies-are-written-beside-the-destination.md`** says the rename fails where
  truncating in place failed; on Windows it also fails where truncating worked — a
  destination another program holds open without delete sharing. Needs a superseding note,
  and perhaps the in-place fallback `writeFileSafely` has.

## Third review, 2026-12-16 (commits `ec528b8..211ff17`): what was not fixed
Found by reviewers reading the code; the ones marked *verified* were read back by hand.
Fixed the same day, with tests: AppleScript escaping, a summoned search stacking a second
one, a transfer box left under a summoned search, Rename→Overwrite using the Recycle Bin
where there is none and failing on a read-only file, menu commands inside an archive, the
diff viewer calling a large insertion "too different", a stale terminal-clipboard target,
a notes file holding `null`, two doc comments on the wrong declarations.
- **Hard links count as the same entry** (`sameEntry` is `os.SameFile` on `Lstat`):
  moving `a/x` onto its hard link `b/x` calls `rename(2)`, which does nothing and reports
  success on POSIX; the note moves, the file does not. Renaming onto a hard link of itself
  skips the clash box and does nothing.
- **Editor messages are lost when it closes** (*verified*): `Editor.HandleKey` clears the
  status on every key, so "Saved …", "Replaced N occurrences" are gone after the Esc that
  closes it, and a status from before F4 is wiped.
- **FIFOs block the event loop** outside copy and Find: F3 (`newFileViewer`), F4
  (`newEditor`), compare by content (`sameContent`) and the diff viewer open a named pipe
  and wait for a writer. `isSpecial` is only checked in `copyNode` and Find.
- **Modes that ignore the umask**: `zip.go` `extractFile` and `writeFileSafely` for a new
  file `Chmod` to 0644 (the copy fix made `createPart` honour the umask).
- **`writeFileSafely` does not `Sync` the temp file** before the rename, so after a power
  loss the renamed file can be empty — the failure it was written against. It also drops
  hard links, ACLs and alternate streams of the file it replaces (editor only).
- **Console**: the trailing redraw from `time.AfterFunc` uses plain `PostEvent` and can be
  dropped on a full queue; an `ESC` followed by a byte in 0x20–0x2f stays pending (up to 8
  bytes) and swallows what follows.
- **Summon in the console view** opens the search; Enter on a result navigates the hidden
  panel and nothing visible happens (also true of Ctrl+F there).
- **`decisions/file-names-are-never-expanded-as-templates.md`** lists the characters left
  unquoted without `~` inside a name (allowed since `98076d3`); needs a superseding or
  amending note.
- **Untested branches** (from a coverage run): the search dialog keeping its cursor on the
  same file when a query is answered again (`searchdialog.go` `apply`); symlink copy onto
  an existing link and its failure cleanup (`fsops.go`); `renameNote` into another
  directory and the `readNotes`-error refusals (`notes.go`, `actions.go`); `saveCache`
  re-marking the index dirty after a failed save; the console's final partial line on a
  read error; the viewer's non-wrap page and Down clamp; the `-search` start-up path.

## Seen while testing, not understood
- The Linux test binary, cross-compiled and run once on scavenger (`192.168.1.92`) on
  2026-12-02, was killed with SIGKILL part of the way through, and
  `TestSearchDialogExplainsItsState` failed before that (it drew "Loading the index…":
  the test waits for `!Building()`, which is already true before the rebuild has started).
  The same suite passes on the ubuntu CI runner. Not looked into further; the machine was
  left alone. The scratch directory `/tmp/near-review` is still there.

## Acceptance
Each item either fixed with a test that fails without the fix, shown not to be a bug, or
consciously declined with a `decisions/` record saying why.
