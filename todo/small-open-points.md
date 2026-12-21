# Small open points and pending decisions

One file for the minor items; promote any of them to its own file if it grows.

## Decisions awaiting the user
- **Alt+digit**: `Alt+1`..`Alt+9` switch tabs, so a quick search cannot start with a digit.
  Either accept, or drop the digit tab keys (then Alt+digit searches).
- **Editor: typing over a selection replaces it** (modern behaviour). FAR by default keeps the
  block text and only drops the selection. Keep or match FAR?
- **Ctrl+P hides the inactive panel** (FAR's definition, chosen over "right panel").

## Cosmetic / minor
- Panel path row shows a ` hidden ` flag whenever hidden files are listed; since that is now
  the default it is always on. Show it only when hidden files are *not* shown, or drop it.
- `TestTrashPaths` on Windows sends two small temp items to the real Recycle Bin on every
  test run; they accumulate. Empty them in the test (SHEmptyRecycleBin is too drastic) or
  mark the test for manual runs.
- Panel heights set by `ensureConsoleBand` (console output band) are persisted in
  `state.json`; after a restart with an empty console the panels stay shorter with a blank
  band until Ctrl+Down. Could reset heights at startup when the console is empty.
- With `mouse = true` the terminal's own text selection needs Shift held (or the terminal's
  override); mention in README.
- Search results within the `search_max_results` cap are whatever map iteration yields;
  sorted alphabetically afterwards. Relevance ordering (prefix matches first) would be nicer.
- Mouse in dialogs (added 2026-12-21 with the editor's wheel/click/drag,
  `decisions/editor-wheel-scrolls-the-view-not-the-cursor.md`): still keyboard-only are the
  input fields (`LineEdit`: click to place the cursor, drag to select), the Commands box of
  the user-menu item dialog (`TextArea` in `usermenu.go`: wheel, click), buttons of
  `ConfirmDialog`/`CopyMoveDialog` (click), and the viewer has no text selection by mouse.
  A dialog opts in by implementing `mouseDialog`/`dragDialog` (`dialogs.go`). The editor's
  drag past the top/bottom edge scrolls only while the mouse moves; a timer would make it
  scroll while held still.
- The `menukey_windows.go` poller runs for the whole process even if the Menu key is unbound.

## Acceptance
Each line either implemented (and removed here), promoted to its own `todo/` file, or
explicitly decided and recorded in README/CLAUDE.md.
