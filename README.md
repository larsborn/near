# NEAR

A keyboard-driven dual pane file manager for the terminal in the spirit of
FAR Manager. One static binary; runs on Linux, macOS and Windows.

```
╔═ 1:src ═╤ 2:home ═════════════════════════════╗╔═ 1:build ═══════════════════════════════════╗
║ ~/src                                         ║║ ~/build                                     ║
║n            Name           │ Size  │   Date   ║║n           Name          │ Size  │   Date   ║
║..                          │     Up│          ║║..                        │     Up│          ║
║near                        │ Folder│2026-10-23║║out                       │ Folder│2026-10-23║
║notes.txt                  *│  1.2 K│2026-10-23║║near-linux-amd64          │  5.9 M│2026-10-23║
╟────────────────────────────┴───────┴──────────╢╟──────────────────────────┴───────┴──────────╢
║ notes.txt  1,234 bytes  2026-10-23 09:30      ║║                                             ║
║ ✎  dual pane file manager, Go + tcell         ║║                                             ║
╚════════ Bytes: 1.2 K, files: 1, folders: 1 ═══╝╚══════ Bytes: 5.9 M, files: 1, folders: 1 ═══╝

~/src>git log --oneline near
 1Help  2Menu  3View  4Edit  5Copy  6Move  7MkDir 8Del   9Menus 10Quit
```

## Features

- **Two panels with tabs.** `Ctrl+Shift+T` new, `Ctrl+W` close,
  `Ctrl+PgUp`/`Ctrl+PgDn`, `Alt+Left`/`Alt+Right` or
  `Ctrl+Shift+Tab`/`Ctrl+Tab` switch, `Alt+1`..`Alt+9` jump (plain `Tab`
  stays the panel switch). Panels look like FAR's:
  `Name │ Size │ Date │ Time` with centred titles, the sort mode as a letter at
  the left of the header, `Up` and `Folder` in the size column, a centred
  `Bytes: …, files: …, folders: …` footer. Everywhere a tab can be opened —
  the search dialog, the folders history, their context menus and hints —
  follows whatever `new_tab` is bound to, so rebinding it once is enough.
  `Ctrl+Shift+<letter>` needs a terminal that reports the modifier (tcell
  asks for modifyOtherKeys/kitty/win32 input); on one that does not, or one
  that keeps `Ctrl+Shift+T` for its own tabs, bind `new_tab` to something
  else in the config.
- **Command line** at the bottom that always has the focus. Printable keys type
  into it; `Tab` still switches panels and the cursor keys still move the
  panel. With text in it, `Enter` runs it in the active panel's directory,
  `Esc` clears it. `Ctrl+Enter` (or `Ctrl+J`) inserts the current entry's name,
  `Alt+Enter` its full path. `cd <dir>` moves the panel instead of spawning a
  shell. `Ctrl+E`/`Ctrl+X` step through the history. `Ctrl+V` (or
  `Shift+Insert`) pastes the first line of the system clipboard, read natively
  on Windows and through `pbpaste`, `wl-paste`, `xclip` or `xsel` elsewhere;
  the same keys paste in dialogs and the editor. On Windows, files copied or
  cut in Explorer are pasted as files instead when the command line is empty:
  `Ctrl+V` copies them into the active panel's directory (moves them, after a
  Cut, and empties the clipboard as Explorer does), with the same progress
  box and "Destination exists" question as `F5`. The other way round,
  `Ctrl+C` / `Ctrl+X` on an empty command line put the selected entries on the
  clipboard as Explorer's Copy / Cut do, to be pasted in Explorer (or back in
  NEAR); with text on the line they keep their meaning (copy the marked text,
  `history_next`).
- **Console view.** A command run from the command line has its output
  captured, coloured, into a console shown while it runs; the prompt returns
  when it has terminated. As in FAR, the panels come back afterwards if they
  were visible, with the tail of the output staying visible in a band under
  them (`console_rows`, default 6) or filling the column of a hidden panel,
  and with the panels switched off (`Ctrl+O`) you stay in the
  console like in a shell: commands at the bottom, output accumulating above,
  `Up`/`Down` recalling the history, `PgUp`/`PgDn` scrolling, `Tab`
  completing the path at the end of the line (a unique match is filled in,
  a second `Tab` lists ambiguous ones), `Ctrl+C` stopping a running command
  (also when the command switched the console to cooked input, in which
  case Ctrl+C arrives as a console event; NEAR restores the console mode
  after every command), `Ctrl+O` bringing the panels back. Nothing reaches
  the hidden panels. A command typed while another one runs waits its turn
  and starts when that one has finished, as in a shell; the console notes
  it with `[queued: …]`. When the running command has asked something — a
  line it wrote without finishing it — `Enter` answers it instead, so
  `git add --patch` and the like work; the right of the input row says
  which of the two `Enter` will do, `Ctrl+Enter` does the other, and
  `Ctrl+D` ends the input. Dragging the
  mouse over console rows, in the full view or the band under the panels,
  marks text and copies it to the clipboard on release.
  Programs that need a real terminal (`interactive_commands` in the config:
  editors, pagers, shells, ssh) run outside instead, as does anything sent
  with `Shift+Enter`.
- **Browse inside ZIP archives.** `Enter` on a `.zip` opens it like a
  directory: subdirectories are walked with `Enter`, `..` and `Esc` go back
  up and out again, `F3` shows a file and `Enter` on one opens it with its
  program through a temporary copy. `F5` extracts the selection to the
  other panel. The archive itself is never written to, so renaming,
  deleting, creating and the rest are refused with a message while you are
  inside one.
- **Esc goes to the parent directory**, `Ctrl+Alt+Left` back to where the
  panel came from and `Ctrl+Alt+Right` forward again. Each panel keeps its
  own list, as one path rather than a tree: opening another directory drops
  whatever lay ahead. Every key is configurable.
- **Network drives are cached.** Listing a directory on a mapped drive or a
  share can take seconds, so those listings are reused while navigating
  (`network_cache_minutes`, default 60; `0` switches it off). A reused
  listing says `cached 12m` at the right of the path row. `Ctrl+R` forgets
  the lot and re-reads, and so does every change NEAR makes itself, so a
  copy, rename or delete is never hidden behind a stale listing.
- **Enter opens a file** with its associated program. On Windows the launch
  goes through a short-lived detached helper so that the program cannot
  attach to NEAR's console and write over the screen. `Ctrl+R` reloads both
  panels and repaints every cell, which repairs a screen that something
  else did write on.
- **Find file** (`Alt+F7`), FAR's dialog: one or several file masks
  separated by commas or semicolons, as in FAR (`*.go;*.md`). A space is
  part of the mask, so `* hin)*` is one mask; quote a mask that needs a
  comma or semicolon of its own (`"a,b*"`). A mask with a path separator
  matches the relative path. Text or
  hex content with case sensitive, whole words and not-containing options,
  folders as results, symbolic links followed, and the search area: from the
  current folder, the current folder only, the selected folders or the
  drive's root. `Esc` stops a long search and keeps what was found. The
  results replace the panel's listing, named by their path below the
  directory, so `F3`/`F4`/`F5`/`F8` and the rest work on them; `Esc` or
  `..` returns to the directory.
- **Everything-like search** (`Ctrl+F`): an in-memory index of every
  file name on all fixed drives by default (`search_roots`, where `"*"` means
  the fixed drives, without network, removable and subst ones, and other
  entries are directories), built in the
  background, cached between runs and kept current by a filesystem watcher.
  On Windows a start does not rebuild it: the index catches up from each
  volume's NTFS change journal, without administrator rights, and only falls
  back to a full rebuild when a journal cannot be used (recreated, wrapped
  after a long absence, disabled, non-NTFS). Words match the name, a term with
  `/` matches the path, `*` and `?` are wildcards. Results are a table like
  Everything's — `Name │ Path │ Size │ Date │ Time`, sorted by name, so the
  names line up in one column instead of starting wherever the directory
  above them happened to end. A narrow window drops everything but the name
  and the path. `Enter` jumps to the file,
  `Ctrl+Shift+T` opens it in a new tab, `Ctrl+Alt+Insert` copies the selected
  result's path and with `Shift` only the directory it is in, `Ctrl+R`
  rebuilds the index. `Up`/`Down`/`PgUp`/`PgDn` move through the results and
  `Ctrl+Home`/`Ctrl+End` jump to the first and last one — plain `Home` and
  `End` edit the query, as in every other text box. `Shift+F10`, the context
  menu key or a right click offer the same with their keys beside them.
- **Quick search by holding Alt**: `Alt+p`, `Alt+h`, `Alt+o` moves the cursor to
  the first name starting with "pho"; keep typing with or without Alt,
  `Up`/`Down` step through matches, `Enter` opens the match. `Ctrl+S` starts it too.
  A character that would leave no match at all is ignored, so what you type
  always names something in the panel.
- **Viewer** (`F3`) like FAR's: lines wrap at words by default, `F2` switches
  wrapping off and `Shift+F2` between word and character wrapping. Unwrapped
  lines that continue beyond the screen edge are marked `»`, and `«` once
  scrolled sideways with `Left`/`Right`. The header shows the mode, encoding,
  size, column and position. `F7` searches and `N` finds the next match:
  every occurrence on screen is marked, the footer says which line was
  found and how many lines hold the text, and the next search offers the
  same text again, selected. What a Find file content search looked for is
  carried over, so `F3` on a result opens on the first hit. Binary
  files are shown as a hex dump. A file too big to hold is not refused: the
  first 64 MB are shown, or 4 MB of a binary one, and the header and footer
  say how much of it that is. The editor does refuse such a file, since
  saving would write back only the part it had.
- **Built-in editor** (`F4`, `Shift+F4` for a new file) modelled on FAR's: `F2`
  save, `Shift+F2` save as, `F7` find, `Shift+F7`/`Alt+F7` next/previous,
  `Ctrl+F7` replace, `Alt+F8` go to line, `Ctrl+Z`/`Ctrl+Shift+Z` undo/redo,
  `Ctrl+Y` delete line, `Ctrl+K` delete to end of line, `Shift`+movement
  selects, `Ctrl+C`/`Ctrl+X`/`Ctrl+V`, `Insert` toggles overwrite, `F1` lists
  the keys. With the mouse: the wheel scrolls the text without moving the
  cursor (the next key returns to it), a click places the cursor, a drag or
  `Shift`+click selects, a double click selects the word.
  CRLF and a UTF-8 BOM are preserved. `Ctrl+F4` uses the external
  editor; `internal_editor = false` makes that the default.
- **Mass rename** (`Ctrl+F6`): regex find/replace with `$1` groups, a `{n}`
  counter with start/step/padding, `{name}` `{ext}` `{date}` `{time}` `{parent}`
  tokens, case conversion and a live preview that flags conflicts. `F4` edits
  the name list in the editor instead. Swaps and chains are handled safely.
- **Notes on files** (`Ctrl+N`): stored in a hidden `.near-notes` JSON file per
  directory, shown below the listing, flagged by `*` in the name column, and
  following renames, copies and moves made within NEAR.
- **Quick launch menu** (`F2`) and any number of **custom menus** (`F9` lists
  them, each may have its own key, menus nest). Items run shell commands with
  placeholders for the current file, the selection and both directories, and
  what they ran goes into the command history like anything else.
  The arrows walk a menu like a folder tree: `Right` enters a submenu as
  `Enter` does, and `Left`, `Backspace` and `Esc` step back out of it one
  level at a time, closing the menu only at the top.
  Menus are edited in place like FAR's user menu: `Ins` inserts a command or
  a submenu, `Del` deletes, `F4` opens the "Edit user menu" dialog (hot key,
  label, command lines), `Alt+F4` edits the menu file, `Ctrl+Up`/`Ctrl+Down`
  move items. Edited menus live in `menus.toml` next to the config. The
  Commands box selects like every other text box: Shift with the movement
  keys, `Ctrl+A` for all of it, `Ctrl+C`/`Ctrl+X`/`Ctrl+V`, word movement
  with `Ctrl+Left`/`Ctrl+Right`, `Ctrl+Y` to drop a line. Commands
  may span several lines and use FAR's symbols: `!.!` name, `!` name without
  extension, `!~` extension, `!\` directory, `!&` selected names, `!@!` a
  file listing the selection, `!?Title?Default!` asks before running, `!!`
  a literal `!`. They are inserted as they are, so write `"!.!"` where a
  name may contain spaces. A command naming a file runs once per selected
  entry, e.g. `pdflatex "!.tex"` on three selected `.tex` files.
- **Folder shortcuts** (`Ctrl+D`): a numbered list of directories. `1`..`9`
  or `Enter` goes to one, `Ins` adds the panel's directory, `Del` removes
  the one under the cursor after asking. They are kept in `shortcuts.toml` next to the
  config and also appear in the locations dialog.
- **Histories**, FAR's keys: `Alt+F8` commands (Enter runs, Shift+Enter edits,
  Delete removes), `Alt+F12` folders (Enter goes, `Ctrl+Shift+T` new tab, Shift+Enter
  other panel), `Alt+F11` viewed and edited files (Enter views, F4 edits,
  Ctrl+Enter jumps to it). Searchable by typing, kept across sessions.
- **Compare** (`Shift+F3`): mark the entries that differ between the panels
  (missing, different size, newer; optionally by content) or show the current
  file of each panel side by side with changed, added and removed lines
  coloured and `n`/`p` to jump between differences.
- **Panel control**, FAR's keys: `Ctrl+O` hides both panels, `Ctrl+P` the
  inactive one, `Ctrl+F1`/`Ctrl+F2` left/right. A hidden panel keeps its
  width, as in FAR, and the console moves into the column it left: the whole
  tail of the last command becomes readable beside the remaining panel,
  which then takes the full height instead of giving rows to a band that
  would only repeat the same lines. `Ctrl+Up`/`Ctrl+Down` make
  both panels shorter/taller, `Ctrl+Shift+Up`/`Ctrl+Shift+Down` the current
  one, `Ctrl+Left`/`Ctrl+Right` move the divider (while the command line is
  empty). `Ctrl+U` swaps panels. Sizes are kept across sessions.
- **Copy path** (`Ctrl+Alt+Insert`): the current entry's full path, or the
  directory when `..` is selected, to the clipboard via the terminal (OSC 52)
  and, on Windows, the clipboard API, elsewhere a native helper where
  available (`pbcopy`, `wl-copy`, `xclip`, `xsel`). Non-ASCII names such as
  `Löschanfrage` are copied unchanged.
- **Copy and move** (`F5`, `F6`) use FAR's dialog: "Rename or move <name>
  to", the destination field, an "Already existing files" choice (Ask,
  Overwrite, Skip, Only newer), "Preserve timestamps" and "Copy contents of
  symbolic links" checkboxes, yellow hotkey letters and the default button in
  braces. The progress box is FAR's too: source, "to", destination, a bar
  with the percentage, a Total section with files and bytes, and a line with
  elapsed time, remaining time and speed. Files are copied in 4 MB blocks, so
  `Esc` cancels at any time, even in the middle of a large file on a slow
  share, and removes the partial target. `Shift+Up`/`Shift+Down` toggle the
  selection and move, as in FAR.
- **Overwriting shows what is at stake.** With "Ask", the "Destination
  exists" box compares the two rather than only counting them: for a single
  clash the destination's path, then the existing entry and the new one on a
  row each with their size and timestamp, and how the new one differs —
  `newer, larger`, `older, smaller`, `newer, same size`, `same size and
  time`, or `a file would replace a directory`. Sameness is spelled out
  rather than left to be inferred: two files of exactly the same size are
  usually the same file again. Several clashes get a row each with
  the sizes side by side, the longest lists cut off with "… and N more".
  "newer" means exactly what the "Only newer" policy acts on.
- **Copy to another name** (`Shift+F5`) is FAR's counterpart to `Shift+F6`:
  it asks for a name, pre-filled with the current one, and copies the entry
  under the cursor beside itself rather than to the other panel — the quick
  way to keep a backup of a file you are about to change. A whole path may be
  typed instead of a bare name (relative ones resolve against the entry's own
  directory), a directory is copied with everything in it, an existing name
  is confirmed before it is overwritten, and an existing directory means
  "copy into it". Like `Shift+F6` it works on the entry under the cursor
  whatever is selected, and it leaves the selection alone.
- **Rename** (`Shift+F6`) asks before it overwrites. A name that is already
  taken opens a box showing both entries with their sizes and times, the
  same comparison the copy flow shows — when two names differ by one letter,
  a message in the status line is too easy to miss. `OK` is the default, so
  `Enter` and `Esc` change nothing; `[ Overwrite ]` goes ahead, moving the
  entry in the way to the Recycle Bin first unless `delete_to_trash` is off,
  in which case the box says it will be deleted for good. A *directory* in
  the way is never offered for overwriting. Changing only the case of a name
  is allowed.
- **Background transfers.** The dialog's `[ Background ]` button (hotkey
  `B`) queues the copy or move without a progress box, and `B` in a running
  progress box sends that transfer to the background too. All transfers go
  through one queue and run strictly one after another, never in parallel.
  While a transfer waits its turn, its box lists the queue: the transfers
  already finished with their outcome, the running one with its percentage,
  the queued ones and its own place. The status line shows what the
  background is doing; `Ctrl+B` lists all transfers, finished ones included
  with done / cancelled / failed, `Enter` shows one's box, `Delete` cancels
  a running or queued one. `Ctrl+Up`/`Ctrl+Down` move a queued transfer
  one place earlier or later, `Ctrl+Home`/`Ctrl+End` to the front or the
  end of the waiting ones; the running transfer is never interrupted or
  overtaken. Quitting with transfers running asks first.
- **Delete to the Recycle Bin.** `F8` and `Delete` move entries to the
  Recycle Bin on Windows, the FreeDesktop trash on Linux (home trash, or
  `.Trash-<uid>` on another filesystem) and `~/.Trash` on macOS; `Shift+F8`
  and `Shift+Delete` delete permanently. `delete_to_trash = false` makes the
  plain keys permanent too. On Windows a network or removable drive has no
  Recycle Bin: there the plain keys ask to delete permanently, also when
  `confirm_delete` is off.
- **Selection keys** as in FAR: `Insert`/`Space` toggle, `Shift+Up`/`Shift+Down`
  toggle and move, `Shift+Home`/`Shift+End` select from the cursor to the
  first/last entry, `Shift+PgUp`/`Shift+PgDn` a page (from an already selected
  entry these unselect instead), `+`/`-`/`*` by pattern and invert, `Ctrl+A`
  all.
- **Apply command** (`Ctrl+G`), FAR's batch command: a shell command template
  run once for every selected entry, one after another in the console view,
  with FAR's substitutions: `!.!` name with extension, `!` name without
  extension, `!~` extension, `!\` directory with trailing separator, `!/`
  without, `!:` drive, `!&` all selected names, `!@!` a temporary file
  listing all selected full paths, `!!` a literal `!`, and
  `!?Title?Default!` which asks once before running. NEAR's `{file}`-style
  placeholders work as well. `Ctrl+C` stops the run and drops the rest.
  Go-to-directory moved to `Alt+F10` / `Shift+F10`.
- **Context menu** (`Shift+F10`, the keyboard Menu key, or a right click): on
  Windows it is Explorer's own shell menu for the entry, submenus included
  (Open with, 7-Zip, Send to, Properties…), rendered as a FAR-style teal
  list with hotkeys. On Linux it offers Open plus "Open with <app>" for every
  desktop application registered for the file type; on macOS Open, Reveal
  in Finder, Quick Look and Get Info. NEAR's own actions follow after a
  separator. `Right`/`Left` open and leave submenus, Esc goes back.
- **Mouse** (`mouse = true`): click moves the cursor and the active panel,
  double-click opens, right-click opens the context menu, the wheel scrolls
  the listing under it and leaves the cursor on its entry (the next key or
  click brings the view back to it); menus and lists take clicks too. The wheel also scrolls the viewer, the
  diff viewer, the editor, a note and the mass rename preview — three lines a
  notch, and sideways with `Shift` or a horizontal wheel where lines are not
  wrapped. Hold Shift to select terminal text while the mouse is enabled
  (terminals that do this keep Shift+click and Shift+wheel for themselves).
- **Slow directories** (network shares, sleeping disks): a directory that
  takes longer than a third of a second to read shows a "Reading directory…"
  box with the elapsed time; `Esc` there gives up and leaves the panel where
  it was.
- Also: selection by glob or regex (`+` `-` `*`), sort menu (`Ctrl+F12`),
  hidden files (`Ctrl+F10`), locations dialog with drives, mounts, bookmarks
  and open tabs (`Alt+F1`), go to path (`Ctrl+G`), viewer with hex mode (`F3`),
  copy/move/mkdir/delete with progress and cancel (`F5`–`F8`), session
  restore, and `F1` with the full key reference generated from your config.

## Install

Download the archive for your platform from the
[releases page](../../releases), unpack it and put `near` (or `near.exe`)
on your `PATH`. Or build from source:

```sh
go build -o near .
```

## Run

```
near                      # restores the last session, or cwd left and $HOME right
near /srv/data ~/projects # explicit left and right directories
near -config ./my.toml    # alternative config file
near -reindex             # force a rebuild of the search index at start
near -search              # start with the search dialog open
near -defaults            # print the default config to stdout
near -version
```

### The search on a global hotkey (Windows)

A running NEAR can be asked for its search dialog from outside: each process
creates the named event `Local\NEAR-search-<pid>`, and setting it opens the
dialog over whatever is on screen. A hotkey tool activates the window, sets
the event, and starts `near -search` when no NEAR is running. In AutoHotkey 1.1,
for NEAR in its own console window:

```autohotkey
^!Space::
    WinGet, id, ID, ahk_exe near.exe
    if (!id) {
        Run, "C:\path\to\near.exe" -search
        return
    }
    WinGet, pid, PID, ahk_id %id%
    WinActivate, ahk_id %id%
    h := DllCall("OpenEvent", "UInt", 0x2, "Int", 0, "Str", "Local\NEAR-search-" . pid, "Ptr")
    if (h) {
        DllCall("SetEvent", "Ptr", h)
        DllCall("CloseHandle", "Ptr", h)
    }
return
```

### The search on a global hotkey (Linux, macOS, FreeBSD)

There a running NEAR opens its search dialog when it receives `SIGUSR1`.
The hotkey of the desktop runs a script that brings the terminal window of
a NEAR to the front and signals that process, or starts `near -search` in a
new terminal when none is running. For X11 with `xdotool`:

```sh
#!/bin/sh
# Start NEAR in its own terminal window, titled NEAR so it can be found again.
start() {
    exec qterminal -e sh -c 'printf "\033]0;NEAR\007"; exec near "$@"' near "$@"
}
pid=$(pgrep -n -x -u "$(id -u)" near) || start -search   # my newest NEAR
# The terminal's window: WINDOWID where the terminal exports a real one
# (xterm, Konsole; QTerminal says 0), otherwise the window titled NEAR.
win=$(tr '\0' '\n' < "/proc/$pid/environ" | sed -n 's/^WINDOWID=//p')
[ "${win:-0}" = 0 ] && win=$(xdotool search --name '^NEAR$' | tail -n 1)
[ -n "$win" ] && xdotool windowactivate "$win" || start -search
# Signal it only once it catches SIGUSR1 (signal 10, bit 0x200 of SigCgt):
# in the first milliseconds of a process the signal would end it instead.
c=$(sed -n 's/^SigCgt:[[:space:]]*//p' "/proc/$pid/status"); c=${c:-000}
[ $(( 0x${c#"${c%???}"} & 0x200 )) -ne 0 ] && kill -USR1 "$pid"
```

## Configuration

Written on first start with every default and a comment for each setting:

| Platform | Path                                             |
| -------- | ------------------------------------------------ |
| Linux    | `~/.config/near/config.toml`                     |
| macOS    | `~/Library/Application Support/near/config.toml` |
| Windows  | `%APPDATA%\near\config.toml`                     |

The same directory holds `state.json` (session, histories, panel sizes) and
`index.gob` (search cache). `near -defaults` prints the current defaults,
useful after an upgrade changed the default keys.

Commands typed at the command line run through `$SHELL -c` (`shell` in the
config), which is a non-interactive shell: `~/.bashrc` returns at its
"not running interactively" guard, so aliases and functions defined there are
missing. Set `shell_rc` to a file without that guard and NEAR sources it
before every command:

```toml
shell_rc = "~/.bash_aliases"
```

### Keys

```toml
[keys]
up_dir = ["Esc"]
mass_rename = ["Ctrl+F6", "Alt+F6"]   # several keys per action are fine
quit = ["F10", "Ctrl+Q"]
```

Key names: `F1`..`F12`, `Shift+F6`, `Ctrl+X`, `Alt+X`, `Ctrl+Alt+Insert`,
`Esc`, `Enter`, `Tab`, `Shift+Tab`, `Space`, `Insert`, `Delete`, `Backspace`,
`Home`, `End`, `PgUp`, `PgDn`, arrows, or a plain character. Only the actions
you list are changed; the rest keep their defaults.

Characters bound to actions (`+`, `-`, `*`, `Space`) trigger the action only
while the command line is empty; otherwise they are typed. `Alt+<character>`
starts a quick search unless that combination is bound, so the defaults keep
Alt+letter free. `Ctrl+Enter` needs a terminal that reports modified Enter
(xterm modifyOtherKeys, kitty keyboard protocol, Windows Terminal); `Ctrl+J`
works everywhere. `command_wait = false` returns to the panels right after a
command finishes instead of waiting for Enter.

### Menus

```toml
[[menus]]
name = "Quick launch"      # the first menu is opened by the quick_launch action (F2)
key = "F2"                 # optional direct key

  [[menus.items]]
  title = "Git status"
  hotkey = "g"
  command = "git status"   # runs in the current directory, waits for Enter afterwards

  [[menus.items]]
  title = "Open in file browser"
  hotkey = "o"
  command = "xdg-open ."
  detach = true            # run in the background, stay in near

  [[menus.items]]
  title = "Tools..."
  hotkey = "t"
  submenu = "Tools"        # opens another [[menus]] entry by name
```

Placeholders in `command` and `cwd` are quoted for the shell:

| Placeholder           | Value                                                        |
| --------------------- | ------------------------------------------------------------ |
| `{file}` / `{path}`   | current entry name / full path                               |
| `{files}` / `{paths}` | selected names / full paths (current entry if none selected) |
| `{dir}` / `{other}`   | this panel's / the other panel's directory                   |
| `{name}` / `{ext}`    | current name without extension / extension without dot       |

They also work on the command line, where text inside quotes is left alone:
a file name inserted with `Ctrl+Enter` is never read as a placeholder, even
if the file is called `{file}`.

Items run like commands typed on the command line: output captured into the
console view, panels back when the command ends with the output kept under
them. Item flags: `nowait` (hand the terminal to an interactive program, no
"press Enter" pause afterwards), `detach` (background, for GUI
apps), `confirm` (ask first), `cwd` (working directory). The same placeholders
work on the command line.

### Search

```toml
search_roots = ["*"]           # "*" = every fixed drive; or directories such as ["~", "/srv/data"]
search_exclude = [".git", "node_modules", "/proc", "/sys"]  # name anywhere, or an exact path
search_max_results = 500
search_index_on_start = false  # true: load it at start-up instead of on the first search
search_watch = true            # keep the index current while near runs
search_watch_max_dirs = 100000 # cap for per-directory watches (Linux, macOS)
```

The index maps each directory to its names, so a change is a small update
rather than a rescan. Searching uses a compact view of all names in one
lowercased buffer, scanned with the vectorised substring search of the Go
runtime: on a five-million-name index a query takes a few milliseconds to a
few tens of milliseconds. Counting stops at 10,000 matches ("10,000+"), so
even one-letter queries return at once.

The index is the only large thing NEAR keeps, and it is not small: about
750 MB for 7.8 million names across two drives — roughly 100 bytes a name —
against 17 MB for the file manager itself. So it is loaded the first time the
search dialog is opened, not at start-up: a session that never searches never
pays for it, and the first search on a large index waits a second or two
while the dialog says what it is doing. `search_index_on_start = true` goes
back to loading it eagerly. Once the index has settled NEAR hands the peak
back to the system and keeps the collector on a short leash, so the figure
stays near what the index actually needs.

Index less with `search_roots` and `search_exclude` if that is still too
much; `search_roots = []` leaves the index empty, and the search dialog then
says so and points at the setting.

Changes arrive through a watcher:

| Platform   | Mechanism                                     | Scope                                                      |
| ---------- | --------------------------------------------- | ---------------------------------------------------------- |
| Windows    | `ReadDirectoryChangesW` with subtree watching | one handle per root, whole tree                            |
| Linux      | inotify via fsnotify                          | one watch per directory, capped                            |
| macOS, BSD | kqueue via fsnotify                           | one watch per directory, capped (needs a high `ulimit -n`) |

Creates, deletes and renames show up within about a third of a second. If the
system reports lost events the index is rebuilt. On Linux, raise
`fs.inotify.max_user_watches` (about 1 KB of kernel memory per directory) and
`search_watch_max_dirs` to cover large trees; beyond the cap, changes in
unwatched directories only show up after the next rebuild (`Ctrl+R` in the
search dialog or the next start). The search dialog's status line shows what
is being watched.

### Notes file

`.near-notes` in each directory, a JSON object from entry name to note text:

```json
{
  "report.pdf": "sent to accounting 2026-10-20",
  "src": "main project\nbuild with make"
}
```

Set `notes_file` in the config to use a different name.

## Development

```sh
make            # build ./near (near.exe on Windows), version from git describe
make check      # gofmt -l, go vet and the headless test suite
make cross      # compile every release target, as CI does
make dist       # build the release archives into dist/
make GO=~/sdk/go1.25.0/bin/go check   # use a specific Go toolchain
```

The Makefile is a thin wrapper around the usual commands:

```sh
go test ./...                           # headless UI tests via tcell's simulation screen
go vet ./... && gofmt -l .
GOOS=linux  GOARCH=amd64 go build -o near-linux-amd64 .
GOOS=darwin GOARCH=arm64 go build -o near-darwin-arm64 .
```

CI runs vet and the test suite on Linux, Windows and macOS for every push.
Pushing a tag such as `v0.0.1` builds the release archives for all platforms
and publishes them on the GitHub release for that tag.
