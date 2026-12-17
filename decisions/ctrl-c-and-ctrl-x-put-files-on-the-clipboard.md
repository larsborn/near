# Ctrl+C and Ctrl+X on the panels put files on the clipboard for Explorer

Date: 2026-12-17
Status: accepted

## Decision
On Windows, with the command line empty and the panels on screen, `Ctrl+C` puts the
selected entries (or the one under the cursor) on the clipboard as Explorer's Copy does,
and `Ctrl+X` as its Cut does: `CF_HDROP` plus `Preferred DropEffect`
(`DROPEFFECT_COPY|DROPEFFECT_LINK`, or `DROPEFFECT_MOVE`). Pasting in Explorer then copies
or moves them; pasting in NEAR (`decisions/ctrl-v-pastes-files-from-explorer.md`) does
the same. Nothing is moved or marked until something pastes.

`Ctrl+X` is also FAR's `history_next` (with `Ctrl+E`), in the defaults and in the user's
config. The user chose (2026-12-17) that `Ctrl+X` cuts on an empty line and stays
`history_next` while text is on the command line; the binding is not changed. With text,
`Ctrl+C` copies the marked text as before. In the console view neither key touches the
panels.

## Why
The user wanted the other direction of the Explorer paste. On an empty line
`history_next` had nothing to step to except after a recalled command was cleared, so
the conflict costs almost nothing; `Down` in the console view and `Alt+F8` still reach
the history.

The data is written as plain clipboard formats with `SetClipboardData`, not as an OLE
data object of NEAR's own: Explorer's paste reads them (tried with Explorer's Paste verb:
a copy, a cut on the same volume and a cut to another drive, each did the right thing).

## Consequences
- After Explorer has pasted a cut, the clipboard still holds it: Explorer tells the source
  that a paste succeeded through the source's data object ("Paste Succeeded"), and plain
  data has no one to tell. Pasting it a second time fails because the files are gone.
  Explorer-to-Explorer clears it. A COM `IDataObject` on the shell thread would fix this.
- Cut entries are not drawn dimmed as in Explorer.
- Linux and macOS have no file clipboard; the keys say so in the status line.
- Inside a zip archive the keys are refused (the entries are not files on disk).
- These are fixed keys in `handleKey`, not actions: the keymap maps a key to one action,
  and `Ctrl+X` has to be both.

## Where
`clipboard.go` (`App.filesToClipboard`), `clipboard_windows.go` (`writeClipboardFiles`,
`setClipboardBytes`), `clipboard_other.go`, `app.go` `handleKey`, tests in
`pastefiles_test.go` and `pastefiles_windows_test.go`.
