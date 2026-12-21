# The wheel scrolls the editor's view and leaves the cursor in the text

Date: 2026-12-21
Status: accepted

## Decision
In the built-in editor the mouse wheel moves the view only (three lines a notch, sideways
with Shift or a horizontal wheel). The cursor stays at its place in the text and may leave
the screen, where it is not drawn; the next key, or a click on the text, ends that and the
view follows the cursor again. Ctrl+Up/Ctrl+Down are unchanged in spirit: they scroll and
keep the cursor on screen, which after the wheel means bringing it into what is shown.

A click places the cursor, Shift+click and a drag select, a double click selects the word.
A drag is only followed by the dialog the left button went down in (`App.dragOwner`), and
in the editor only when it went down on the text.

The wheel also scrolls the viewer, the diff viewer and the mass rename preview. In the
notes box (`TextDialog`) it moves the cursor instead, because that box has no view apart
from the cursor.

## Why
FAR's editor drags the cursor along when the wheel scrolls. That works there because a FAR
block is persistent and independent of the cursor. NEAR's selection runs from an anchor to
the cursor, so a cursor pulled along by the wheel would change what is selected — select
something, scroll to look at another place, and the selection is a different one. Leaving
the cursor alone is also what every GUI editor does.

## Consequences
`Editor.free` says the view is detached; `Draw` skips "keep the cursor visible" while it is
set and hides the cursor when it is out of view. `HandleKey` clears it first thing, so any
key (also one that moves nothing, like F1) snaps the view back. Code that moves the cursor
outside `HandleKey`/`HandleMouse` has to clear it too. Dragging past the top or bottom
scrolls one line per mouse movement; there is no timer, so holding still does not scroll.

## Where
`editor.go` (`scroll`, `HandleMouse`, `HandleDrag`, `posAt`, `Draw`), `mouse.go`
(`wheelDelta`, `dragOwner`), `dialogs.go` (`dragDialog`), `viewer.go`, `compare.go`,
`rename.go`, `editormouse_test.go`, README "Mouse" and "Built-in editor".
