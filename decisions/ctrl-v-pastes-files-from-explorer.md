# Ctrl+V on the panels pastes files copied or cut in Explorer

Date: 2026-12-17
Status: accepted

## Decision
On Windows, when the clipboard holds files (`CF_HDROP`), the command line is empty and the
panels are on screen, `Ctrl+V` and `Shift+Insert` paste the files into the active panel's
directory instead of pasting text (`decisions/ctrl-v-reads-system-clipboard.md` still holds
everywhere else: with text on the command line, in the console view, in dialogs and the
editor, and whenever the clipboard holds no files).

- Explorer's Copy pastes a copy; its Cut (`Preferred DropEffect` = `DROPEFFECT_MOVE`
  without `DROPEFFECT_COPY`) pastes a move. No effect given means a copy.
- The paste runs straight away through the transfer queue, like `F5`/`F6` after their
  dialog: progress box, "Destination exists" question, Esc to cancel, notes travel along.
  There is no dialog before it, as in Explorer.
- After a move that finished without an error the clipboard is emptied, as Explorer does
  after pasting a Cut, but only when the clipboard's sequence number shows nothing was
  copied since it was read.
- A file copied into the directory it is already in is refused before anything runs
  (Explorer would make `name - Copy`; NEAR makes up no names, `Shift+F5` copies to a new
  one). Cut files already in the directory are left out; if that is all of them, nothing
  happens.
- Inside a zip archive the paste is refused like every other change to the archive.

## Why
The user wanted Explorer's Copy/Cut and NEAR's paste to work together. Doing the move
in NEAR (the "optimized move" of the shell's clipboard protocol) and then emptying the
clipboard needs no OLE data object of NEAR's own: the "Paste Succeeded" /
"Performed DropEffect" replies would mean writing to Explorer's data object through
`OleGetClipboard`, and Explorer handles a cleared clipboard the same way.

Files win over text only on an empty command line: with text typed, `Ctrl+V` is clearly
a text paste, and Explorer puts no text on the clipboard with files anyway.

## Consequences
- Linux and macOS have no file paste; their file managers use other clipboard formats
  (`x-special/gnome-copied-files`, `NSFilenamesPboardType`). `readClipboardFiles` is a stub
  there.
- NEAR's own copy actions do not put files on the clipboard, so nothing copied in NEAR
  can be pasted into Explorer.
- Explorer's Cut/Copy verbs called from outside an Explorer window (Shell.Application,
  `IContextMenu` with no window) do nothing, so no test drives Explorer itself;
  `TestPasteAfterACutInAnotherProcess` (opt-in, `NEAR_GUI_TESTS=1`) uses a .NET
  `DataObject` in PowerShell, which reaches the clipboard the same way (OLE, rendered when
  asked for).

## Where
`clipboard.go` (`clipFiles`, `App.pasteFiles`), `clipboard_windows.go`
(`readClipboardFiles`, `emptyClipboardIfUnchanged`), `clipboard_other.go`, `app.go`
`handleKey`, `actions.go` (`transferPaths`, split out of `doCopyOrMove` for sources that
do not share a directory), `transfers.go` (`transfer.after`), tests in
`pastefiles_test.go` and `pastefiles_windows_test.go`.
