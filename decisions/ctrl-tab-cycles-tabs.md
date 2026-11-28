# Ctrl+Tab and Ctrl+Shift+Tab also cycle the tabs

Date: 2026-11-28
Status: accepted

## Decision
`next_tab` and `prev_tab` gain `Ctrl+Tab` and `Ctrl+Shift+Tab` alongside the keys they
already had:

```toml
next_tab = ["Ctrl+PgDn", "Alt+Right", "Ctrl+Tab"]
prev_tab = ["Ctrl+PgUp", "Alt+Left", "Ctrl+Shift+Tab"]
```

Plain `Tab` is untouched and still switches panels (`switch_panel`), which is FAR's
behaviour; only the Ctrl combinations are new.

## Why
Asked for: "Ctrl+Tab and Ctrl+Shift+Tab should cycle through the open tabs like Alt+Right
and Alt+Left does right now". It is what browsers and editors do, so it is what the fingers
expect. Added rather than replacing, since the existing keys are FAR's.

## Consequences
- **The terminal has to report the modifier.** tcell asks for modifyOtherKeys / kitty /
  win32 input, which is also what `Ctrl+Shift+T` needs
  (`decisions/new-tab-is-ctrl-shift-t.md`). A terminal that collapses `Ctrl+Tab` to `Tab`
  would switch panels instead of tabs; the three older bindings still work there.
  Some terminal emulators also keep `Ctrl+Tab` for their own tabs.
- The developer's live config lists these actions explicitly, so those two lines were
  changed there as well (`live-config-not-regenerated.md`).

## A trap in the test helper
`eventFor` turned `Shift+Tab` into `KeyBacktab` with **no** modifiers, because `keyName`
adds the Shift back itself. That silently dropped the Ctrl from `Ctrl+Shift+Tab`, so the
test would have fed a plain `Shift+Tab`. It now keeps every other modifier:

```go
if mod&tcell.ModShift != 0 {
    return tcell.NewEventKey(tcell.KeyBacktab, 0, mod&^tcell.ModShift)
}
```

`TestCtrlTabCyclesTabs` asserts the round trip through `keyName` before testing the
behaviour, so the helper cannot quietly lie again.

## Where
`config.go` (the `next_tab`/`prev_tab` defaults), `app_test.go` (`eventFor`),
`homeend_test.go` (`TestCtrlTabCyclesTabs`), README "Two panels with tabs".
