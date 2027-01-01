# The wheel scrolls a panel's listing and leaves the cursor on its entry

Date: 2027-01-02
Status: accepted

## Decision
Over a panel the mouse wheel moves the listing only, three rows a notch, and stops at both
ends. The cursor stays on its entry and may leave the view, where it is not drawn. Any
key brings the view back to the cursor before it acts; a click puts the cursor on the
entry under the mouse where the wheel left the view. The wheel scrolls the panel it is
over, active or not, and does not change the active panel.

Before, the wheel moved the cursor by three entries.

## Why
Requested: "the mousewheel should scroll the pane but not move the selection". Looking
further down a directory should not change which entry F3/F5/F8 or Enter act on. This is
the same rule as in the editor (`editor-wheel-scrolls-the-view-not-the-cursor.md`) and
what Explorer does. FAR moves the cursor with the wheel; deliberately not matched.

## Consequences
`Tab.free` says the view is detached: `EnsureVisible` then only keeps `Top` inside the
listing. `handleKey` clears it on every tab first thing, so a key never acts on a cursor
that is out of sight — also with a dialog open. Code that moves a tab's cursor from
somewhere other than a key or a click has to clear it too if the cursor must be seen.
Lists and menus (`ListDialog`) still move their cursor with the wheel.

## Where
`model.go` (`Tab.free`, `Scroll`, `EnsureVisible`), `mouse.go` (`handleMouse`), `app.go`
(`handleKey`), `TestWheelScrollsPanelWithoutTheCursor` in `contextmenu_test.go`, README
"Mouse".
