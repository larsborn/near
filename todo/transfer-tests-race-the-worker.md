# Two transfer tests read the status before the worker has started the file

## What
`TestTransferSendToBackgroundAndCancel` (`transfers_test.go`) and
`TestTransferQueueViewAndHistory` (`transfers_history_test.go`) fail now and then on a
loaded machine. Seen on the Windows dev box on 2027-01-01 while another process was
hammering the disk (whole suite 60 s instead of 7 s): each failed in roughly half the runs,
on an untouched `HEAD` (8d081b5) as well, so it is not caused by any recent change.

## Why it happens
Both tests start a copy and look at the state straight away:

- `transfers_test.go:139` expects `a.transferStatus()` to contain
  `Background: Copying huge.bin` right after `key(a, "B")`. When the worker goroutine has
  not yet set the transfer's `item`, `transferStatus` prints `filepath.Base("")`, i.e.
  `Background: Copying .  (Ctrl+B)` — the message in the failure.
- `transfers_history_test.go:48` expects the queue box to show `%` or `running` for the
  first transfer, which also needs the worker to have begun.

Nothing waits for the worker between starting the transfer and the assertion.

## Options
- In the tests: `waitFor` the transfer's snapshot to have a non-empty `item` (or
  `total > 0`) before asserting — the smallest fix.
- In the product: `transferStatus` showing `Copying .` for the first few milliseconds is a
  cosmetic wart of its own; it could leave the name out (`Background: Copying…`) while
  `item` is empty. That would not fix the tests, which want the name, but is worth doing
  at the same time.

## Acceptance
Both tests pass 20 times in a row under load (`go test -count=20 -run
'TestTransferQueueViewAndHistory|TestTransferSendToBackgroundAndCancel' .` while something
else keeps the disk busy), and the status line never shows `Copying .`.
