# The editor keeps a file's encoding, and saves without a moment of no file

Date: 2026-11-28
Status: accepted

## Decision
**Encoding.** A file that is valid UTF-8 is edited as UTF-8, as before. A file that is not
is taken to be Windows-1252 and written back the same way; the title bar says `CP1252`.
Reading and writing are exact for all 256 byte values — the five that Windows-1252 leaves
undefined (0x81, 0x8D, 0x8F, 0x90, 0x9D) are carried as the control characters of the same
number — so a file in *any* single-byte encoding comes back byte for byte where it was not
edited, even if it is not really Windows-1252 and looks wrong on screen.

If something is typed that the encoding has no byte for, saving does not replace it with a
question mark: it asks, with Cancel as the default, whether to save the file as UTF-8
instead.

**Saving.** `writeFileSafely` writes a temporary file beside the target and renames it over
it. A symbolic link is followed, so the file it points to is written rather than the link
replaced. Where the temporary file cannot be created or the rename is refused, it writes in
place as before. "Save as" onto a different existing file asks first.

**Pasting.** Carriage returns are normalised in `Editor.insert`, the one place every
insertion passes, so a paste from the Windows clipboard no longer leaves `\r` at the end of
each line.

## Why
Found in a code review and reproduced. The editor converted the bytes to runes directly, so
every byte that is not valid UTF-8 became U+FFFD, and saving — even without touching
anything — wrote that back: `caf\xe9` became `caf\xef\xbf\xbd`. Opening a legacy text file
and pressing F2 damaged every accented character in it.

Refusing to open such files was the alternative. It was rejected because these are ordinary
files on a Windows machine — old sources, `.ini` and `.bat` files, exports — and an editor
that cannot touch them is not much use; treating the bytes as a single-byte encoding makes
the common case right and every other case harmless.

Saving in place meant that a write failing half way (full disk, share gone) left a truncated
file and no original, the same shape of bug as the cancelled overwrite.

## Consequences
- A UTF-8 file with a single stray invalid byte is treated as Windows-1252 as a whole: its
  multi-byte characters show as two or three Western characters each. It still saves back
  exactly, so nothing is damaged; the display is the hint that the file is broken.
- Saving by rename gives the file a new identity on disk: hard links keep the old contents,
  and on Windows the hidden attribute and non-inherited ACLs of the old file are not carried
  over.
- UTF-16 files are still refused as binary (they contain NUL bytes).

## Where
`editor.go` (`newEditor`, `cp1252`, `decode1252`, `encode1252`, `encoded`, `save`,
`writeFileSafely`, `insert`, the Save as handler, the title bar), `reviewfixes2_test.go`
(`TestEditorKeepsWindows1252`, `TestEditorSavesSafely`,
`TestEditorPasteNormalisesLineEnds`).
