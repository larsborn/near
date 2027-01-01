# Queued transfers are reordered in the Ctrl+B list; the running one keeps its place

Date: 2027-01-01
Status: accepted

## Decision
In the transfers list (`Ctrl+B`) `Ctrl+Up`/`Ctrl+Down` move the transfer under the cursor
one place earlier or later among the *waiting* transfers, `Ctrl+Home`/`Ctrl+End` to the
front or the end of them. The running transfer cannot be moved and nothing can be moved
ahead of it: reordering never pauses or restarts a transfer. On the running or a finished
transfer the keys only say so in the status line.

The list is refilled from the queue on every key, with the cursor kept on the same
transfer, so a key always works on the order as it is now and not on the one drawn when
the list was opened.

A transfer of a single entry is listed by that entry's name ("Copying a.bin to …")
instead of "Copying 1 entries to …".

## Why
Requested: "I want to be able to re-order operations that have been sent to background".
`Ctrl+Up`/`Ctrl+Down` are the keys that already move items in the user menu, so the list
behaves like the other editable list. Moving a queued transfer ahead of the running one
would mean pausing a copy in the middle of a file, which the queue cannot do; that was
left out rather than approximated by cancelling and re-queueing, which would throw away
the work done. The names are there because three queued "Copying 1 entries to D:\x"
lines cannot be put in any meaningful order.

## Consequences
The only way to get something done before the running transfer is still to cancel that
one. Pausing a transfer is a separate feature if it is ever wanted. The order is not
saved anywhere; the queue does not survive NEAR.

## Where
`transfers.go`: `transferQueue.move`, `showTransfers` (`fill`, `OnKey`),
`transfer.describe`. Tests in `transfers_reorder_test.go`. README "Background transfers".
