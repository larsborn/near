# Paths the user types are expanded; paths NEAR builds itself are not

Date: 2026-11-28
Status: accepted

## Decision
There are two ways a path enters NEAR, and they are now treated differently.

- **Built from a listing** — entering a directory, the copy source, history entries, search
  results, tab restore: `absPath` makes it absolute and clean and changes nothing else.
- **Typed by the user** — the copy/move destination, Shift+F5, F7, Shift+F4, "Go to
  directory", `cd`, the editor's "Save as": `userPath(base, typed)` expands `~` and
  environment variables and resolves relative paths against `base`.

Two rules keep typed input from being mangled as well:

- **What exists as typed is meant literally.** The copy dialog is filled in with the other
  panel's directory, which may itself contain a `$`; if the text names something that exists
  it is used as it stands. (Text starting with `~` is always expanded.)
- **Only variables that are set are expanded.** `expandPath` used `os.ExpandEnv`, which
  replaces a reference to an unset variable with nothing: `cost$USD` became `cost`. Now
  `$NAME`, `${NAME}` and `%NAME%` are replaced only when `NAME` exists in the environment,
  and `$5` or a lone `$` are never touched.

Config values (`search_roots`, `search_exclude`, bookmarks) still go through `expandPath`,
as they are typed text too.

## Why
Found in a code review and reproduced: `navigate` called `absPath`, which called
`expandPath`, on every path — so a directory called `cost$USD` could not be entered
("cannot find …\cost"), `$RECYCLE.BIN` likewise, and with the other panel in `…\in$BOX` an
F5 wrote a file called `in` into the parent directory. A move would have put files in the
wrong place the same way.

Expansion is a convenience for what a person types. A name that came out of a directory
listing is already exact, and running it through a shell-like substitution can only make it
wrong.

## Consequences
- F7 with `~/name` now creates the directory under the home directory; it used to test the
  expanded path but create the unexpanded one, making a directory literally called `~` in
  the process's working directory.
- One case stays ambiguous by nature: typing a path that does not exist yet and contains a
  reference to a variable that *is* set, when the reference was meant literally
  (`D:\$TEMP stuff\new.txt` with `TEMP` set). It is expanded. Creating the directory first,
  or picking it in the panel, avoids it.
- Callers must pick: `absPath` for anything derived from a listing, `userPath` for text.

## Where
`model.go` (`absPath`, `userPath`), `config.go` (`expandPath`, `dollarEnv`), the call sites
in `actions.go` (`copyOrMove`, `copyAsCurrent`, `makeDir`), `app.go` (`edit_new`,
`goto_path`), `cmdline.go` (`handleCd`), `editor.go` (Save as), `reviewfixes_test.go`.
