# Where there is no Recycle Bin, Delete is a permanent delete and always asks

Date: 2026-12-02
Status: accepted (adds to `delete-to-recycle-bin.md`)

## Decision
On Windows, F8/Delete in a directory on a network drive (UNC path or `DRIVE_REMOTE`) or a
removable drive does not call the shell at all. It becomes the permanent delete of
Shift+F8, with the box "Delete N entries permanently?" and the line "There is no Recycle
Bin here: what is deleted is gone." The box is shown even with `confirm_delete = false`.

## Why
Second code review, 2026-12-02. `SHFileOperationW` with `FOF_ALLOWUNDO |
FOF_NOCONFIRMATION` deletes permanently, silently, wherever the volume has no bin, and
NEAR then reported "Moved N entries to the Recycle Bin". Someone who has switched
confirmations off has done so because the bin is the safety net; where it is missing the
question is the only one left.

`FOF_WANTNUKEWARNING` was considered instead and not used: it makes the shell show its own
window, from a program that has none, behind a terminal — untested, and a hidden modal box
would look like a hang. `SHQueryRecycleBinW` was tried as the test and is not usable: it
reports "path not found" for a local disk whose bin has never been used (measured on `P:`).

## Consequences
Two cases are not seen and still delete permanently while saying otherwise: a local disk
whose Recycle Bin is switched off, and an entry larger than the bin
(`todo/code-review-findings-2026-12-02.md`). Elsewhere (Linux, macOS) nothing changes:
every file system gets a trash.

## Where
`actions.go` (`deleteSelected`), `trash_windows.go` / `trash_unix.go` (`trashAvailable`),
`review2_fsops_test.go`.
