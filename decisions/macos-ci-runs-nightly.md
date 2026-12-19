# macOS is tested nightly, not on every push

Date: 2026-12-19
Status: accepted

## Decision
`ci.yml` tests on Linux and Windows for every push. macOS has its own workflow,
`macos.yml`: once a night (03:17 UTC) when main has a commit from the last 25 hours, and by
hand (`gh workflow run macos.yml`, or the Actions tab). The darwin builds are still
cross-compiled on every push.

## Why
On 2026-12-16 and 2026-12-17 two of five runs failed only because the macOS job never got
a GitHub-hosted runner: no runner name, no steps, cancelled after 15 minutes in the queue.
A run with a cancelled job counts as failed and emails the user, and no workflow setting
makes a job that never started count as passed (`continue-on-error` and `timeout-minutes`
apply once it runs). The user chose (2026-12-19) nightly and on demand over keeping it on
every push or dropping it.

## Consequences
- A macOS-only breakage shows up the next morning, not on the push that caused it.
- A missing runner can still fail the nightly run, at most once a day.
- Code that only macOS runs (AppleScript "Get Info", `pbcopy`/`pbpaste`) is tested
  only there.

## Where
`.github/workflows/ci.yml`, `.github/workflows/macos.yml`, `todo/verify-ci-and-other-platforms.md`.
