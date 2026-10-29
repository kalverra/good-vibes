# Phase 1 handoff: CI example

## Done

- Added "Run the check in GitHub Actions" to `docs/guides/git-hooks.md`. It has a complete job: checkout,
  `setup-go` from `go.mod`, `go install ...@latest`, `go test ./...`, and `good-vibes check` (no `--fast`).
- Added notes on `fetch-depth: 0`, not using `--fast`, and pinning the version (Go `tool` directive or mise,
  linked to the install guide).
- Updated the guide's front matter summary and tags (`ci`, `github-actions`).
- Regenerated `docs/llms.txt`.

## Deviations

- The design said the guide is the only file. `docs/llms.txt` changed too, because the summary changed and the
  index is generated from it. The task list already named it.
- The example sets `fetch-depth: 0`. The design did not mention it. The stale scan reads git history, and a
  shallow clone would hide drift.

## Open issues

None. `good-vibes docs lint` and `go test ./...` pass.

## Files touched

- `docs/guides/git-hooks.md`
- `docs/llms.txt`

## Next-phase notes

No further phases. The change is ready for `good-vibes done`.

## Run log

- Mode: simple
- Checkpoints: task-1, task-2
- Verify: passed
- Rounds used: 1 of 3
