# In the console view, actions that work on a panel's entries do nothing

Date: 2026-12-02
Status: accepted (makes `console-view-semantics.md` true)

## Decision
With both panels hidden (Ctrl+O, or after a command), a key bound to an action that works
on what a panel shows is ignored: cursor movement, Enter, Esc as "parent directory",
selecting, F3/F4/F5/F6/F7/F8, rename, notes, sort, compare, the context menu, Apply
command, copying the path, switching the active panel (`panelOnly` in `keys.go`). A
character bound to such an action (`+ - *`, Space) is typed on the command line instead.
Alt+letter does not start a quick search.

Everything else still works: help, quit, the panel-visibility and size keys, menus, the
histories, search and Find file, go to / drives / shortcuts, back and forward, tabs,
transfers, Run command, and inserting the current name or path.

Ctrl+U (swap panels) with one panel hidden keeps the visible panel the active one.

## Why
`console-view-semantics.md` already said "nothing reaches the hidden panels", but only
Up/Down/Tab/paging were handled; the rest fell through to the key map. Second code review,
2026-12-02, reproduced: Esc on an empty line moved the invisible panel to its parent
directory, and F8 asked to delete an entry that was not on screen.

## Where
`app.go` (`handleKey`, `swap_panels`), `keys.go` (`panelOnly`), `review2_cmd_test.go`.
