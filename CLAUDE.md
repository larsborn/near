# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`near` is a FAR Manager–style dual pane file manager for the terminal, written in Go on
`github.com/gdamore/tcell/v2`. Single `package main`, no subpackages. It targets Linux first
but builds and is developed on Windows.

## Git workflow

**Always commit and push when a piece of work is done** — do not leave changes sitting in the
working tree. Run `make check` (gofmt/vet/tests) first, commit with a message that says what
changed for the user, then `git push`. The repo has a local `user.email` matching the first
commit's author; keep committing as that. Releases are separate: they are cut only when asked,
by tagging `vX.Y.Z` and pushing the tag (see below).

## Open tasks — `todo/`

`todo/` is the durable memory of open tasks and unresolved questions — one Markdown file
per task (kebab-case filename). Treat it as the work queue; check it when picking up work.

- **Write tasks here autonomously.** Whenever an open question, deferred fix, or follow-up
  arises that isn't being done right now, create `todo/<slug>.md` for it — don't rely on it
  living only in the conversation.
- **Each file must be self-contained.** Assume the reader has *none* of the originating
  conversation's context: state what it is, why it matters, current status/findings, the
  relevant files/commands, options already considered, and clear acceptance criteria.
- **Delete a task file when the task is resolved** — don't leave stale "done" markers; git
  history preserves it. Keep files updated as understanding changes.
- **Remind the user of open tasks at the start of a new conversation** — briefly list
  what's in `todo/` so nothing is silently forgotten.
- **These are pre-backlog notes**, not a formal backlog. Resolving a task means either
  *doing* it or *promoting* it — e.g. moving it into a real backlog once one exists (issue
  tracker, project board). If a backlog is introduced, migrating a `todo/` file there (and
  deleting it here) is a valid resolution.

## Decisions — `decisions/`

`decisions/` is the durable record of choices made in conversation that cannot be derived
from the code: a FAR behaviour deliberately matched or deliberately deviated from, a
default, a storage location, a naming rule, a scope cut. One Markdown file per decision
(kebab-case, template in `decisions/README.md`: Decision / Why / Consequences / Where).

- **Write them autonomously**, in the same commit as the change they describe.
- **Never rewrite history**: a changed mind gets a new file and the old one is marked
  `Status: superseded by <file>`.
- **Resolving a `todo/` item that required a choice produces a decision file.**
- **Read the relevant decisions before changing related behaviour**, as with `todo/`.

## Commands

A `Makefile` wraps everything below: `make` (native binary, `near`/`near.exe`), `make check`
(gofmt-check + vet + test, the pre-commit gate), `make cross` (every release target, like CI),
`make dist` (release archives like `release.yml`), `make clean`. `GO=<path>` picks the toolchain;
`go.mod` needs Go 1.25, and on the Linux box the system Go is 1.18, so use
`make GO=~/sdk/go1.25.0/bin/go …` there (or put `~/sdk/go1.25.0/bin` first on `PATH`).

```sh
go build -o near.exe .                               # Windows build (dev box)
GOOS=linux  GOARCH=amd64 go build -o near-linux-amd64 .
GOOS=darwin GOARCH=arm64 go build -o /tmp/near-mac . # keep the macOS build compiling
go vet ./... && gofmt -l .                           # both expected to be clean
go test ./...                                        # whole suite (~7 s, includes live watcher tests)
go test -run 'TestEditorBasics|TestWatcherNative' -v .   # single tests
./near.exe -defaults > config.toml                   # print the current default config
./near.exe -config ./some.toml                       # run against an alternative config
```

Windows resources (icon `assets/near.ico`, version info, manifest) are described in
`winres/winres.json`; `go-winres make --in winres/winres.json --out rsrc --arch amd64,arm64`
(tool: `go install github.com/tc-hib/go-winres@latest`) regenerates the committed
`rsrc_windows_*.syso` files that `go build` links automatically. Regenerate after changing the
icon or the metadata; `release.yml` regenerates them with the tag's version before building.

CI (`.github/workflows/ci.yml`) runs gofmt/vet/tests on Linux and Windows on every push (macOS
only nightly and on demand, `macos.yml`: its runners are often unavailable) and
cross-compiles every release target. A `v*` tag triggers `release.yml`, which builds archives
for linux/darwin/windows/freebsd with `-X main.version=<tag>` and publishes them with
`gh release create`. Releases are cut by tagging: `git tag -a v0.0.2 -m ... && git push --tags`.

The developer's live config is `%APPDATA%\near\config.toml` (Windows) and is the user's file:
when a default changes, only the affected line is edited there, on request, never the whole
file regenerated (`decisions/live-config-not-regenerated.md`); `config.toml.bak` next to it is
the first version. `menus.toml` in the same directory holds menus edited inside NEAR.

## Architecture

**Event loop and key routing** (`app.go`). `App.run` draws, polls one tcell event, handles it.
`handleKey` has a strict precedence that every new feature must respect:

1. If any dialog is open, the top of `App.dialogs` gets the key. Nothing else runs.
2. Active quick search (`qsActive`) consumes printable keys, Alt+char, Backspace, Up/Down, Esc, Enter.
3. An unbound Alt+char starts a quick search (FAR behaviour). Bound Alt combinations win, which is
   why default bindings avoid Alt+letter.
4. The command line is always focused: with text in it, Enter/Esc/editing keys go to it; printable
   characters go to it unless the line is empty **and** the character is bound to an action
   (`+ - * Space`).
5. Otherwise `keymap[keyName(ev)]` → `doAction(name)`.

In the console view (`hideAll`) an action that works on a panel's entries is dropped before
step 3 (`panelOnly` in `keys.go`; a new such action has to be added there), so nothing
reaches panels that are not on screen.

**Dialogs** are anything drawn over the panels: `Dialog` interface = `HandleKey(a, ev)` +
`Draw(a)`. Input, confirm, list (menus/histories), text (notes), mass rename, search, viewer,
diff viewer and the editor are all dialogs on one stack. Callbacks run after `a.pop()`, so a
callback may push the next dialog (menus → submenus, replace loop, save prompts). A dialog
gets the mouse only if it also implements `mouseDialog` (presses and wheel; `wheelDelta` in
`mouse.go` turns the wheel into lines/columns) and drags only as a `dragDialog` — the
editor is the one that does (`decisions/editor-wheel-scrolls-the-view-not-the-cursor.md`). The
`ListDialog.OnKey` hook is how histories implement Delete/Ctrl+T/Shift+Enter. A list with
`Menu` set also takes Right into a submenu (`ListItem.Sub`) and Left/Backspace out of it.
Both menu kinds nest by passing a `back func()` that reopens the level above
(`openMenuLevel`, `showMenuLevel`), which `OnClose` calls, so Esc steps out one level; the
user menu's editing keys carry that function along so an edit does not lose the way back.

**Actions** are strings. Adding one means touching three places: the default `[keys]` table inside
`defaultConfigTextFor` (`config.go`), the `switch` in `doAction` (`app.go`), and `actionHelp`
(`keys.go`, feeds the F1 screen). Menus from the config are bound as `menu:<name>`.
Key names are canonicalised by `keyName` (tcell event → "Ctrl+Shift+Up", "F5", "a") and
`normKey` (config string → same form); tests build events with `eventFor` in `app_test.go`, which
needs a case for each special key it is asked for (it silently sends a rune otherwise).

**Config** (`config.go`): the defaults *are* the TOML text in `defaultConfigTextFor` — it is parsed
to produce the default `Config`, then the user's file is decoded over it. BurntSushi/toml merges
maps (`[keys]`: unlisted actions keep defaults) but replaces slices (`[[menus]]`,
`search_exclude`). `TestDefaultConfigParsesOnEveryPlatform` guards the embedded text.
Folder shortcuts (`shortcuts.go`, Ctrl+D) are `cfg.Bookmarks` edited in place and written to
`shortcuts.toml`, which `loadConfig` then prefers over the `[[bookmarks]]` of config.toml —
the same arrangement as menus below.
Menus edited inside NEAR (`usermenu.go`: Ins/Del/F4/Alt+F4/Ctrl+Up/Down in a menu list, FAR's
"Edit user menu" dialog with a `TextArea` for the command lines) are written to `menus.toml` in
the config dir; `loadConfig` prefers that file over the `[[menus]]` of config.toml. Menu commands
and Apply command share `expandApply` (FAR's `!` symbols, inserted unquoted) and `askPrompts`.
A template is expanded in **one pass** (`expandTemplate`: FAR symbols and `{file}`-style
placeholders in one `strings.Replacer`), and text typed on the command line has its
placeholders expanded **outside quotes only** (`expandFor`) — a file name must never be read
as a template; `insertIntoCmd` quotes by allow-list (`needsQuoting`)
(`decisions/file-names-are-never-expanded-as-templates.md`).

**Panels and drawing** (`model.go`, `draw.go`). `Panel` holds `Tab`s; a `Tab` is a directory
listing with cursor, selection map, sort, per-directory notes and a cursor-position memory.
`App.navigate` is the only way to change a tab's directory (it records folder history).
A tab with `Find != nil` (`findfile.go`, Alt+F7) lists search results instead: entry names are
paths relative to `Tab.Path`, so `filepath.Join(t.Path, e.Name)` stays valid everywhere; `loadTab`
re-checks the results instead of reading the directory, `navigate`/`goUp` leave the mode.
A tab with `Zip != nil` (`zip.go`) browses a zip archive: `Tab.Path` is the archive and
`zipState.dir` the place inside it, `readTab` lists from `zipState.items` (read once, with
implied directories added), and `enterCurrent`/`goUp` step in and out. The archive is
read-only: `inArchive(what)` refuses every mutating action, and `Tab.diskDir()` is what a
copy destination resolves to so nothing is ever aimed inside a file. Files are extracted to
a temp dir for F3 and Enter (`cleanZipTemp` on quit) or to the other panel with F5.
Directory listings of network drives are cached (`dircache.go`, `network_cache_minutes`,
`isNetworkPath` per platform in `drives_*.go`): `listDirWait` (cached, used by `navigate` and
`loadTab`) versus `listDirFresh` (disk, used by `reloadTab`/`reloadAll`, which every mutation
already calls). The cache holds unfiltered listings, `visible` applies `show_hidden`, and
Ctrl+R calls `dirs.clear()`. A tab reusing a listing carries `CachedAt`, shown in the path row.
Directory reads go through `listDirWait` (`slowdir.go`): the listing runs in a goroutine, and
after `slowDirDelay` a "Reading directory…" box polls for Esc, which returns `errDirCancelled`
so `navigate`/`loadTab` keep the previous state. `listDirFn` is the hook tests use to slow it.
`draw.go` lays out: two panels (`panelChrome` = 7 fixed rows per panel, `bottomRows` = 3 for
status, command line, key bar), hidden/resized panels (`hidden`, `hideAll`, `heights`, `split`),
then the dialog stack. With exactly one panel hidden the console takes the freed column at full
height and the lone panel grows to the full height instead of leaving room for the band
(`decisions/console-fills-a-hidden-panels-column.md`); `drawConsole(x, top, w, height, full)`
is therefore not always full width, and everything mouse-related works off `App.conArea`. The FAR-like column layout (centred titles, `│` separators, sort letter,
`Up`/`Folder`, centred footer) is matched by `TestPanelLooksLikeFar`.

**Copies and moves** (`transfers.go`) are `transfer`s on a single `transferQueue` whose one
worker goroutine runs them strictly in order; progress lives in the transfer under its mutex,
the worker posts `EventTransfer`/`EventTransferDone`, and `TransferDialog` is just a modal view
of that state (Esc cancels via an atomic flag, B pops the dialog and the transfer continues in
the background). The copy/move dialog (`copydialog.go`) returns `copyOptions` incl. `Background`.
Files are copied in `copyChunk` blocks so cancellation is checked mid-file.
`copyFile` writes to `.near-part-*` beside the destination and renames at the end, so a
cancelled overwrite keeps the old file; `moveTree` merges directory onto directory and never
clears a destination first; `renameMany` undoes a batch that fails
(`decisions/copies-are-written-beside-the-destination.md`, `move-overwrite-merges-directories.md`).
Entries that would land on each other are refused before anything runs (same-named search
results, `decisions/entries-that-would-collide-are-refused.md`); `mergeMove` reports
`errStayed` when "Only newer" left files behind, which is not a failure. Notes are written
only after `readNotes` succeeded — `loadNotes` (for display) hides errors, and saving the
empty map it then returns deletes the notes file. `trashAvailable` decides whether F8 can
use the Recycle Bin at all.
Paths from a listing go through `absPath` (no expansion), typed ones through `userPath`
(`decisions/typed-paths-expand-listed-paths-do-not.md`). "Only newer" is `copyFlags.OnlyNewer`,
asked per file by `copyFlags.replaces` — never once per directory. Extracting from a zip
(`extractTo` → `extractPlan`) goes through the same "Destination exists" box and policy.
An event that says something has *finished* (`EventCommandDone`, `EventTransferDone`,
`EventIndexDone`, `EventSearchResult`) is posted with `postSurely`, which waits for room when
tcell's queue is full; plain `PostEvent` drops it, and NEAR then waits for ever. Progress
events may be dropped.
**Other long operations** (delete, content compare) still run synchronously in the event loop
and call `a.progress(title, item, -1, -1)`, which redraws and returns false if Esc is queued.
That poll (`escPending`, also used by the slow-directory box) drops keys but keeps every
other event in `App.deferred`, which `handleEvent` works through afterwards — a command or
transfer finishing meanwhile must not be lost.

**Shell, console and editor** (`commands.go`, `console.go`): commands typed at the command
line go through `runCommandLine` → `runInConsole`: started with stdout/stderr on a pipe, no
stdin, output fed to `Console` (SGR-aware line buffer) by a goroutine that posts
`EventConsole`/`EventCommandDone`; `hideAll` is switched on so `draw` shows the console instead
of the panels, and it stays on. The command's end comes from `cmd.Wait()` in its own goroutine,
not from the pipe closing — a background child (`start prog`) keeps the pipe open, and the
reader simply goes on feeding the console. On Windows the reader passes output through
`decodeConsoleOutput`: what is not UTF-8 is taken to be in the console's code page (cmd's own
commands write 437/850) — `decisions/console-command-ends-with-the-shell.md`. While a command runs, Enter queues what was typed
(`queueTyped` → `cmdQueue`, the same queue Apply command uses) unless `App.feeding()` says
the command is being talked to — it left an unfinished line (`Console.Pending`) or has been
fed before (`cmdFed`) — in which case Enter answers it; Ctrl+Enter does the other one and
`drawCmdLine` says which is which. In that view Tab is path completion (`complete.go`: unique
match filled in, second Tab on the same text lists candidates in the console). Ctrl+C → `killTree` (platform: taskkill /T or SIGTERM to the
process group). Programs in `interactive_commands`, Shift+Enter, menu items and the external
editor use `runShell` instead, which suspends tcell, runs via `shellCommand` (platform file;
`cmd /S /C` with raw `CmdLine` on Windows, `sh -c` elsewhere), optionally waits for Enter, resumes.
Both paths pass the command line through `shellScript`, which prefixes `. <shell_rc>` (plus
`shopt -s expand_aliases` for bash) on its own line when `shell_rc` is set, so aliases work. `editFileThen(path, external, done)` is the single entry for editing — the
built-in `Editor` dialog calls `done` from its close callback, the external editor blocks, so
callers (mass rename's F4 flow) must not assume synchronous completion.

**Search index** (`search.go`, `watch*.go`). `Index.dirs` is `map[directory]nameBlob` (every
directory is a key), chosen so watcher events are cheap to apply. A `nameBlob` (`nameblob.go`)
is the directory's names in one byte run, each length-prefixed with a varint — a `[]string`
cost 16 bytes of header per name, a blob costs 1. Names are addressed by ordinal, which is
what the flat view's `nameIx` records, and `removeAt` swaps the last name into the hole so the
other ordinals stay valid (`decisions/index-names-are-blobs-not-string-slices.md`). `at`/`each`
alias the blob, so copy before keeping. Changing this invalidated the cache format, which
`LoadCache` refuses so the index is rebuilt. Nothing is read at start-up
unless `search_index_on_start`: `App.ensureIndex` (idempotent via `App.indexStarted`) loads the
cache, starts the watcher and catches up when `showSearch` first runs, in a goroutine, with
`Index.Loading` driving a dialog line (`decisions/index-loads-on-first-search.md`). Build walks `search_roots`
in a goroutine (`expandRoots`: `"*"` = every fixed drive from the platform `fixedDrives` in
`drives_*.go`, nested roots dropped); results are announced by posting `EventIndexDone`/`EventIndexChanged` to the
tcell screen (the loop only redraws). Watch backends implement `fsWatcher`: `watch_windows.go`
is a native recursive `ReadDirectoryChangesW` (one handle per root); `watch.go` wraps fsnotify
with one watch per directory, capped by `search_watch_max_dirs`. Events are batched, a create is
applied as remove+add (idempotent), overflow triggers a rebuild. On Windows the tests exercise
both backends (`TestWatcherNative`, `TestWatcherPortable`); the fsnotify path is what Linux runs.
Cache is a gob *stream* in the config dir — a header, then the directories in ~1 MB chunks
(`writeCache`/`readCache`): gob holds a whole value in memory before writing it, and the map
as one value made every save allocate 1.7 GB (`decisions/index-cache-is-written-in-chunks.md`).
Never encode the map, or anything else of the index's size, as a single gob value. The
single-value cache of earlier versions is still read and then rewritten; older formats are
rejected and rebuilt, and so is a cache built for other `search_roots`/`search_exclude`
(`decisions/index-cache-belongs-to-its-roots.md`).
`saveCache` moves those positions to "now" only while `journalsLive` — a working watcher has
applied everything since they were taken; after `Build` they stay at the pre-walk marks until
the `CatchUp` that follows (`decisions/journal-positions-move-only-under-a-watcher.md`).
The cache also stores a change-journal position per volume (`journalPos`); on Windows
`startIndex` runs `Index.CatchUp` (`usn_windows.go`: unprivileged USN journal read, which
strips names, so changed *parent directories* are resolved by file id and reconciled with
`syncDirs` through `apply`) instead of rebuilding; any unusable journal → `RebuildAsync`.
Searching goes through `flatIndex` (`flatindex.go`): all names lowercased in one byte buffer
scanned with `bytes.Index`, plus parallel `off/dirIx/nameIx` arrays; the map stays the source of
truth (results are verified against it, so stale entries are skipped). Directories live there as
`dirs` plus one `lowBuf`/`lowOff` byte buffer of their lowercased forms, and `dirIndex` binary
searches the sorted `dirs[:dirsBuilt]` rather than keeping a map of all 846 k of them. The view is built after
`Build`/`LoadCache`, appended to in `apply` (map removals swap the last name into the hole and
re-append it), and compacted by a rebuild only once `flatChurn` reaches `flatSlack` — a
rebuild is a second 750 MB view beside the first, and it is built with that much room for
appends (`decisions/flat-view-is-compacted-after-enough-changes.md`). Counting
stops at `searchCountCap`. On the developer's 5M-name index every query is < 50 ms.
The index is also the whole memory footprint: `buildFlatIndex` measures the map and allocates
its buffers exactly (an estimate made `append` copy a 190 MB buffer), and `releaseMemory`
(`memory.go`) runs after start-up, after `EventIndexDone` and after each compaction to call
`debug.FreeOSMemory` and scale GOGC to a fixed 384 MB of headroom
(`decisions/index-memory-is-returned-to-the-system.md`). Together with the blobs and the lazy
load, 2886 MB resident became 755 MB when searching and 16 MB when not (about 100 bytes per
name: 0.9 GB on the 8.86 M names of 2027-01); `todo/index-memory-and-search-speed.md`
has the breakdown of what is left and how to measure it.

**Editor** (`editor.go`): lines as `[][]rune`; every mutation goes through `edit(r1,c1,r2,c2,ins)`
which returns an `editRec`; undo/redo replay those records, consecutive typing is merged.
A file that is not valid UTF-8 is read and written as Windows-1252 (`cp1252`, `decode1252` /
`encode1252`, byte-exact for all 256 values); saving goes through `writeFileSafely` (temp file
and rename, in place as a fallback) — `decisions/editor-keeps-a-files-encoding.md`.

**Platform files** use build tags: `platform_windows.go`/`platform_other.go` (hidden attribute,
drives/mounts, open-with-OS, shell), `watch_windows.go`/`watch_other.go`.

## Testing approach

All UI tests are headless via `tcell.NewSimulationScreen`: `testApp(t)` builds a temp tree and an
`App`, `key(a, "Ctrl+F6")` / `typeText` feed `handleEvent` directly (no run loop), `screenText(a)`
dumps the rendered screen for assertions. To look at a layout change, write a throwaway test
that prints `screenText` and run it with `-run ... -v`. Watcher tests poll with `waitFor`.
A one-off test that loads the developer's real 5-million-entry cache was used for timing;
name searches are ~0.3 s there, which is why the search dialog only searches when no key is
queued (`SearchDialog.dirty` + `HasPendingEvent`).

## Gotchas

- Every goroutine that does real work starts with `defer guard()` (`crash.go`): a panic outside the event loop
  cannot be recovered by `main`, and without it the terminal stays in raw mode on the
  alternate screen. New goroutines need the same line. The session is saved after every
  command and once a minute, not only on quit (`decisions/crashes-give-the-terminal-back.md`).

- Do not patch Go source through a bash heredoc/`sed`/`printf` when the text contains `\n` or
  `\"`: the escapes become real newlines (this broke `draw.go` once). Use the Edit/Write tools, or
  write the patch script to a file first.
- `tcell.Style.Decompose()` returns three values; take `_, bg, _ :=` before calling `.Background(bg)`.
- `keyName` reports Ctrl+H/I/M as Backspace/Tab/Enter; they cannot be bound separately.
- Ctrl+Enter only arrives as a distinct key on terminals with modifyOtherKeys/kitty/win32-input
  support (tcell enables them); Ctrl+J is the bound fallback.
- Build artifacts `near.exe`, `near-linux-*` live in the repo root and are git-ignored.
- The Explorer context menu's COM objects live on the shell thread (`shellthread_windows.go`,
  `onShellThread`), an STA that dispatches window messages between calls; every
  `shellMenu` method goes through it. Without message dispatch "Properties" never shows its
  sheet. Tests that open real windows run only with `NEAR_GUI_TESTS=1`.
- The search can be asked for from outside: on Windows each process owns the named event
  `Local\NEAR-search-<pid>` (`summon_windows.go`), setting it posts `EventSummon` →
  `summonSearch`, and `near -search` starts with the dialog open. The global hotkey itself
  is not NEAR's; it is in the user's AutoHotkey script
  (`decisions/search-is-summoned-by-a-named-event.md`). Elsewhere the same request is
  `SIGUSR1` (`summon_other.go`, `decisions/search-is-summoned-by-a-signal-on-unix.md`),
  sent by a script behind the desktop's hotkey (README).
- A GUI program launched from NEAR on Windows can call `AttachConsole(ATTACH_PARENT_PROCESS)`
  and write over the drawn screen (Electron does). `osOpen` therefore goes through a detached
  `near -open <path>` helper with no console of its own (`platform_windows.go`,
  `decisions/open-via-detached-helper.md`); `-open` must stay ahead of `ensureConsole` in
  `main.go`. Ctrl+R (`refresh`) calls `Screen.Sync` to repair a screen anyway.
- On Windows tcell runs the console in input mode 0x288 (VT input, window input, extended
  flags; measured on a live instance, the mouse flag is not part of it). A program sharing the
  console can change it; `restoreConsoleInput` (`console_windows.go`) sets it back after every
  console command. Ctrl+C that arrives as a console control event instead of a key is turned
  into `EventInterrupt` (`interrupt.go`), which stops the running command; without
  `signal.Notify` the Go runtime would end the process on it. To try such things against a
  real console, `%LOCALAPPDATA%\Temp\nearrepro\repro.ps1` starts a test instance in its own
  conhost window and `inject.py` writes key records or control events into it.
