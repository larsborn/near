# A file that may not be written is not saved over, and a byte order mark stays outside the encoding

Date: 2026-12-02
Status: accepted (adds to `editor-keeps-a-files-encoding.md`)

## Decision
**Read-only.** Before `writeFileSafely` writes its temporary file it opens the target for
writing. If that is refused, the save fails with that error and nothing is replaced.

**Byte order mark.** A UTF-8 byte order mark is three bytes written before the text, not a
character of it. A file that has one and is not valid UTF-8 otherwise is still edited as
Windows-1252 and written back byte for byte, mark included.

**Messages.** What is reported while the editor is open (a failed save, "Not found",
"Replaced N occurrences") is shown in the editor's bottom row until the next key.

**Empty files.** A file that was empty and is saved without anything typed stays empty.

## Why
Second code review, 2026-12-02. Saving by rename asks the *directory* for permission, so on
Linux and macOS a `chmod 444` file in a writable directory was replaced silently; on
Windows the rename was refused and the error went to a status row the editor covers, so a
failed save looked like a successful one. With the mark kept inside the text,
`encode1252` met U+FEFF, for which Windows-1252 has no byte, and every save of such a file
asked to convert it to UTF-8 — the conversion the encoding rule exists to prevent.

## Consequences
A file writable through its group but owned by someone else still becomes the editing
user's when saved (new inode); extended attributes go the same way as the hard links and
ACLs already listed. Saving over a read-only file needs the attribute removed first.

## Where
`editor.go` (`writeFileSafely`, `encoded`, `text`, `Draw`, `HandleKey`),
`review2_editor_test.go`.
