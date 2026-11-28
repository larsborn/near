# A console command ends when the command does, and its output is decoded

Date: 2026-11-28
Status: accepted

## Decision
**When it ends.** `runInConsole` takes a command's end from `cmd.Wait()`, in a goroutine of
its own. The goroutine reading the output pipe is separate and goes on until the pipe
closes. Normally both happen together; when the command is over and the pipe is still open,
NEAR waits `consoleDrainGrace` (300 ms) for the last output and then gives the prompt back.
Whatever a process left behind writes later still appears in the console.

**What the bytes are.** On Windows the reader passes each read through
`decodeConsoleOutput`. Output that is UTF-8 — allowing for a character cut by the end of the
read — passes unchanged. Anything else is converted from the console's output code page
(`GetConsoleOutputCP`, the system OEM code page when there is no console to ask) with
`MultiByteToWideChar`. Elsewhere the function does nothing.

## Why
Both found in a code review and reproduced on Windows.

The reader used to wait for the pipe to close and only then call `Wait`. A pipe closes when
the *last* process holding it ends, and anything a command starts in the background inherits
it: `start /b ping -n 5 127.0.0.1` returned at once but NEAR showed it as running for four
seconds — for a program that stays open, for as long as it stays open — and Ctrl+C found
nothing to stop, the shell being long gone.

`cmd`'s own commands (`dir`, `type`, `echo`) write in the console's code page: `dir /b` of
`grüße-ä.txt` arrived as the bytes `67 72 81 e1 65 2d 84` (code page 437), and the console showed
replacement marks for every umlaut.

Switching the console to UTF-8 with `chcp 65001` before each command was the alternative.
It was rejected because the console is shared: the change would outlive NEAR and alter the
terminal the user returns to.

## Consequences
- Output from a background child can arrive after the prompt is back, as in a shell.
- The choice between UTF-8 and the code page is made per read. A read that mixes the two
  (rare) is decoded as one or the other, and code-page text that happens to be valid UTF-8
  — a few box-drawing pairs — is taken for UTF-8.
- A multi-byte code page (932, 936 …) whose character is cut by the end of a read shows
  that one character wrongly.

## Where
`console.go` (`runInConsole`, `consoleDrainGrace`), `console_windows.go`
(`decodeConsoleOutput`, `utf8Text`, `decodeCodePage`), `console_other.go`,
`reviewfixes_windows_test.go` (`TestCommandEndsWithTheShellNotItsChildren`,
`TestConsoleOutputInACodePage`).
