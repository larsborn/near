# The search dialog lists results as a table, sorted by name

Date: 2026-11-28
Status: accepted

## Decision
The Ctrl+F result list is a table with a header row, laid out like the panel's and like
Everything's: `Name │ Path │ Size │ Date │ Time`.

- The **name** comes first, in its own column, so it starts at the same screen column on
  every row. It keeps the plain colour and is bold under the cursor.
- The **path** follows, dimmed, truncated from the left (`fitRight`) so the deepest
  directories — the part that tells two hits apart — survive.
- Name and path share what is left after the fixed columns, 55 % to the name.
- `searchColumns` drops **Size**, **Date** and **Time** when the dialog is narrower than the
  fixed columns plus 40, rather than squeezing five columns into nothing.

Results are now sorted by **file name, then path** (`sortByName`), not by whole path.

The index stores names only, so size and time come from an `os.Lstat` of the rows actually
drawn, cached in `SearchDialog.info` and thrown away when the results change. A failed stat
is cached too, so a vanished file is not re-stat'ed on every keystroke.

## Why
Asked for with a side-by-side screenshot of Everything: "the search result dialog should look
more like this (split name and path for example)". The old list printed `dir\name` on one
line with the directory dimmed, so every name began at a different column and the eye had
nothing to run down — which is the whole reason Everything has a Name column.

Sorting by name follows from the layout rather than being a separate idea: a column of names
that is not in name order is no more readable than the paths were. It also groups the same
name found in several directories, which is what the reported search ("rentenversi") was
full of.

Reading size and time off the disk is the one piece that costs anything. It is bounded by
what is on screen, cached per result set, and only happens in a dialog the user has opened —
searching itself still touches nothing but memory.

## Consequences
- The dialog is one row taller (the header), so `listTop` moved from `y+3` to `y+4`; the
  mouse hit test reads it, so clicks still land on the row they point at.
- A long name is truncated with `…` and may lose its extension on a narrow window. The
  status line and `Ctrl+Alt+Insert` still give the whole path.
- Results are no longer grouped by directory. Anyone who wants that can type part of the
  path as a term, which already narrows by directory.

## Where
`searchdialog.go` (`searchCols`, `searchColumns`, `header`, `center`, `SearchDialog.info`,
`stat`, `Draw`, `apply`), `flatindex.go` (`sortByName`), `search.go` (the map-scan fallback),
`searchlayout_test.go`, README "Everything-like search".
