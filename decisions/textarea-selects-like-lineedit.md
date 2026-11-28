# The multi-line box selects like the single-line one

Date: 2026-11-28
Status: accepted

## Decision
`TextArea` (`textarea.go`) — the user menu's **Commands** box — has a selection, and it works
the way `LineEdit`'s does so the two are not two different controls to learn:

- Shift with `Left`/`Right`/`Up`/`Down`/`Home`/`End`/`PgUp`/`PgDn`/`Ctrl+Left`/`Ctrl+Right`/
  `Ctrl+Home`/`Ctrl+End` extends the selection; the same keys without Shift drop it, and a
  plain `Left`/`Right` collapses it to its near or far end.
- `Ctrl+A` selects everything. (`LineEdit` already did this; the notes editor's `Ctrl+A`
  still means Home — see `todo/notes-editor-duplicates-textarea.md`.)
- `Ctrl+C`/`Ctrl+Insert` copy, `Ctrl+X` cuts, `Ctrl+V`/`Shift+Insert` paste over it.
- Typing, `Enter`, `Backspace` and `Delete` replace or remove it.
- Selected cells are drawn reversed, as in `LineEdit`.

The selection is a pair of `taPos{row, col}`, with the anchor's row set to -1 when there is
none — the two-dimensional version of `LineEdit.Anchor`. `deleteSelection` joins the lines
the selection spanned.

Word movement (`Ctrl+Left`/`Ctrl+Right`), `Ctrl+Home`/`Ctrl+End`, `PgUp`/`PgDn`, `Ctrl+K` and
`Ctrl+E` came along at the same time: the box is a text editor and those were simply missing.
`PgUp`/`PgDn` need a page size, so `Draw` records the height it was given.

## Why
Reported against the Commands box of "Edit user menu": `Ctrl+A` and "stuff" did nothing. It
had no selection model at all — only arrows, Home/End, Backspace, Delete, `Ctrl+Y` and paste.
Every other place NEAR takes text (the command line, every input dialog) selects, so the one
multi-line box that did not was the odd one out.

`Ctrl+K` and `Ctrl+E` were added because `TextDialog`, the other multi-line editor, has them;
`TextArea` is now a superset of it, which is what makes the unification in the todo possible.

## Consequences
- `Ctrl+A` in the Commands box no longer does nothing; it does not mean Home there, unlike
  in the notes editor, until that one is unified too.
- Drawing a line that holds part of the selection goes through three `print` calls instead of
  one. Only lines inside the selection take that path.
- `TextArea` still has no horizontal scrolling: a line longer than the box is truncated and
  the cursor stops being shown past the right edge. That was already so and is unchanged.

## Where
`textarea.go` (`taPos`, `Selection`, `SelectedText`, `deleteSelection`, `move`, `wordLeft`,
`wordRight`, `HandleKey`, `Draw`), `textarea_test.go`,
`todo/notes-editor-duplicates-textarea.md`.
