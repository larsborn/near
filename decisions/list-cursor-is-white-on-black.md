# The cursor row of a list in a dialog is white on black

Date: 2027-01-01
Status: accepted

## Decision
In the `far` theme the cursor row of a grey list (transfers, histories, search results,
every `ListDialog` that is not a menu) is white on black. It was black on teal.

## Why
Reported while reordering transfers in the `Ctrl+B` list: "the color for selected items is
hard to tell apart from the non-selected". Both rows had black text, and teal against
silver is a weak difference in brightness on many terminal palettes. White on black is
what FAR itself uses for the selected item of a list in a dialog, and what NEAR's menus
(`MenuCursor`) already use, so foreground and background both change.

## Consequences
Inputs and the active button stay teal; only list cursors changed. The `plain` theme
(reverse video) is untouched.

## Where
`theme.go` `farTheme` `ListCursor`; used by `ListDialog.Draw` (`dialogs.go`) and the
search dialog (`searchdialog.go`).
