# Final fix handoff

## Done

- `turnEnd.settle` sleeps one `t.poll` before the confirming `get` when the done file exists, so the check really
  happens one poll later, as `GLOSSARY.md`, `docs/guides/herdr.md`, and the design promise.
- `TestTurnEndSettlesOnDoneFileAfterOnePoll` records the confirming get's time and asserts it comes at least one poll
  after the file was seen.
- `roleAdapter.finish` and `roleAdapter.resume` send a still-working agent that already wrote its done file through
  `a.settle` again and re-read its state, instead of failing the turn. A working agent without the file keeps the
  existing error.
- Added `TestFinishSettlesWorkingAgentAfterDoneFile`: the fake hc reports idle with the file, then working on the next
  `get`, and the turn settles.
- Every default reviewer prompt now names the verdict file and, when the prompt names one, the done file as its only
  writes, and stops after both. A hosted reviewer no longer has to choose between its template and the runner's done
  section.
- Added `TestDefaultReviewPromptsAllowDoneFile`: it renders all four reviewer templates and rejects exclusive-write
  wording that conflicts with the done section.
- Updated the design's Approach, Risks, and Verification text, the reviewer-prompt paragraph in
  `docs/concepts/orchestrated-runs.md`, and the stale `newCoreRunner` comment to match.

## Checks

- `go test -race ./...`
- `go run ./cmd/good-vibes docs generate --check`
- `go run ./cmd/good-vibes docs names`
- `go run ./cmd/good-vibes docs fences`
- `go run ./cmd/good-vibes docs lint`
- `good-vibes check done-file-turns`

## Commit

Fix done-file turns for reviewers and late work

Hosted reviewer prompts said the verdict was the only write and to stop at once, so reviewers could not follow the
runner's done-file section and a correct verdict failed after five nudges. The confirming poll also ran before its
interval, and a working agent after its done file failed the turn; both now behave as documented.
