# The notes editor duplicates TextArea, and has fallen behind it

## What
NEAR has two multi-line edit controls that do the same job:

- `TextArea` (`textarea.go`), used by the user menu's **Commands** box
  (`usermenu.go`, `MenuItemDialog.cmds`).
- `TextDialog` (`dialogs.go`, around the `TextDialog` type), the **notes** editor opened with
  `Ctrl+N`. It carries its own `Lines [][]rune`, `Row`, `Col`, `Top` and a parallel copy of
  the same movement and editing code.

## Why it matters
They have drifted. On 2026-11-28 `TextArea` gained a selection — Shift with the movement
keys, `Ctrl+A` select all, `Ctrl+C`/`Ctrl+X`/`Ctrl+V`, selection-aware Backspace, Delete,
Enter and typing, word movement, `Ctrl+Home`/`Ctrl+End` and `PgUp`/`PgDn`
(`decisions/textarea-selects-like-lineedit.md`). `TextDialog` got none of it, so the notes
editor still cannot select anything, and its `Ctrl+A` means *Home* while the same key in
every other text box in NEAR means *select all*. That inconsistency is exactly the kind of
thing that gets reported as a bug.

## What to do
Make `TextDialog` hold a `*TextArea` instead of its own lines, keeping only what is actually
its own: the title, the `OnSave` callback, the `modified` flag and the Esc/`Ctrl+S`/`F2`
handling.

The groundwork is done — `TextArea` is now a superset of what `TextDialog` can do, including
the two keys only `TextDialog` had (`Ctrl+K` kill to end of line, `Ctrl+E` end of line).

Sketch:

```go
type TextDialog struct {
    Title    string
    Area     *TextArea
    OnSave   func(text string)
    modified bool
}
// textDialog(): newTextArea(text), then put the cursor at Area.end() — the
// notes editor opens with the cursor after the existing text.
// text():      strings.TrimRight(d.Area.String(), "\n ")   (unchanged)
// HandleKey(): Esc / Ctrl+S / F2 as now, then
//              before := d.Area.String(); d.Area.HandleKey(ev, a)
//              if d.Area.String() != before { d.modified = true }
// Draw():      the box and hint as now, then
//              d.Area.Draw(a, x+2, y+1, w-4, h-3, th.Input, true)
```

Two tests reach into the internals and need the new field:
`app_test.go` (`d.Lines = [][]rune{{}}` → `d.Area.Set("")`) and `homeend_test.go`
(`d.Lines[1]` → assert on `d.Area.String()`).

## Watch out for
- `TextDialog.text()` trims trailing newlines and spaces; `TextArea.String()` does not. Keep
  the trim in `text()`.
- The notes editor opens with the cursor at the **end** of the text; `TextArea.Set` leaves it
  at the start.
- `modified` currently flips on every editing key. Comparing the text before and after is
  simpler and more accurate (a key that changes nothing no longer marks the note dirty), and
  notes are small enough that the comparison costs nothing.

## Acceptance
`Ctrl+N` offers the same selection and clipboard keys as the user menu's Commands box, the
duplicated movement and editing code in `dialogs.go` is gone, and `go test ./...` passes —
in particular `TestNotes` and `TestHomeAndEndInMultiLineEditors`.
