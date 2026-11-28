# Extracting from a zip asks before overwriting, like a copy

Date: 2026-11-28
Status: accepted

## Decision
F5 inside an archive now honours the copy dialog's "Already existing files" choice, which it
used to ignore:

- **Ask** (the default): if any file to be written already exists, the same "Destination
  exists" box as for a copy is shown, comparing each existing file with the archive's entry
  (size and time, `zipInfo` standing in for a file), with Overwrite / Skip existing / Cancel.
- **Overwrite**, **Skip**, **Only newer** apply without asking; "Only newer" compares the
  entry's time in the archive with the file's.

Each file is extracted to a `.near-part-*` file and renamed, as copies are
(`copies-are-written-beside-the-destination.md`), and the archive is opened once for the
whole extraction instead of once per file.

## Why
Found in a code review and reproduced: `extractToDir` did `os.Create(dst)` for every entry,
so extracting over an existing file replaced it without a word, even though the dialog on
screen offered "Ask". Archives are exactly where this bites — unpacking a second time, or
into a directory that already has a `readme.txt`.

Opening the archive per file made extraction quadratic in the number of entries; fixing the
overwrite meant rewriting that loop anyway.

## Consequences
- An extraction that meets existing files now stops to ask once. Nothing is written before
  the answer.
- The status line says how many existing files were left alone.

## Where
`zip.go` (`extractTo`, `extractPlan`, `zipPlan`, `zipInfo`, `extractFile`, `zipName`),
`actions.go` (`copyOrMove`), `reviewfixes2_test.go`
(`TestZipExtractionAsksBeforeOverwriting`).
