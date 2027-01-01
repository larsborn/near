# Selected entries are drawn in a fixed yellow, not the terminal's palette yellow

Date: 2027-01-02
Status: accepted

## Decision
In the `far` theme selected (marked) entries in the panels use the RGB colour `#FFFF00`
(`selYellow`), with and without the cursor on them. Every other colour of the theme stays
a palette colour.

## Why
Reported: "the color for selected items is hard to tell apart from the non-selected", "the
yellow is still hard to see". FAR's selection colour is the console's bright yellow, which
the classic console draws as `#FFFF00`. Terminals choose their own palette: Windows
Terminal's default scheme draws bright yellow as a pale `#F9F1A5`, next to white folders
(`#F2F2F2`) on the same navy. Which entries are selected decides what F5/F6/F8 act on, so
this one colour must not depend on the palette.

## Consequences
On a terminal without true colour tcell picks the nearest colour it has (226 of the 256,
also `#FFFF00`). A user's terminal colour scheme no longer changes this colour. Headers,
notes and hot keys keep the palette yellow; they do not carry state.

## Where
`theme.go`: `selYellow`, `farTheme` `Selected` and `CursorSel`; drawn in `draw.go`.
