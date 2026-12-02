# A file name is text: nothing in it is expanded, and it is quoted unless known harmless

Date: 2026-12-02
Status: accepted (adds to `far-symbols-unquoted.md`)

## Decision
- **Templates** (Apply command, menu items) are expanded in **one pass**: FAR's symbols
  (`!.!`, `!&`, …) and NEAR's placeholders (`{file}`, …) are replaced together, so what one
  of them puts in is never read again for the other.
- **The command line** (and the Run command box) is typed text that may contain names put
  there by Ctrl+Enter. `{…}` placeholders are expanded there **outside quotes only**.
- **Inserting a name** quotes it unless it consists of letters, digits and `. _ - / + @ :`
  (and `\` on Windows) and does not start with `-` or `~`.
- **Windows quoting** doubles the backslashes at the end of a quoted path (`"C:\\"`), which
  programs read as `C:\`; a single one escaped the closing quote.

## Why
Second code review, 2026-12-02, reproduced: with a file called `{file}&calc.exe` under the
cursor, Ctrl+Enter put `"{file}&calc.exe"` on the command line and Enter ran
`""{file}&calc.exe"&calc.exe"` — the placeholder inside the name was replaced by the
quoted name, the quotes ended early, and `&calc.exe` was a command. The same happened to
the names `!&` puts into a template. File names come from archives and downloads; they
must not be able to run anything.

The list of characters that triggered quoting was a list of characters known to be
dangerous and lacked the backtick, the line break and cmd's `% ^ , ; =`. A list of what is
known to be harmless cannot be one short in the dangerous direction.

## Consequences
`"{file}"` typed on the command line with quotes around it is no longer expanded — the
placeholders bring their own quotes, so there was never a reason to write that. Unquoted
`!.!` in a template is still inserted as it is, as FAR does and as
`far-symbols-unquoted.md` records. Not solved: cmd expands `%NAME%` inside quotes too, and
a name starting with `-` is still an option to the program that receives it (it is quoted,
which does not help) — `todo/code-review-findings-2026-12-02.md`.

## Where
`commands.go` (`expandFor`, `expandTemplate`, `placeholderPairs`, `needsQuoting`,
`shQuote`), `applycmd.go` (`expandApply`), `usermenu.go`, `cmdline.go` (`insertIntoCmd`),
`review2_cmd_test.go`.
