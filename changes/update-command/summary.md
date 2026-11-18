---
slug: update-command
run: 20261118-002810-update-command
outcome: done
generated: 2026-11-18T00:38:28Z
---

# Run summary: update-command

## Outcome

- Status: done
- Branch: update-command
- Close-out: drafted
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 2
- Duration: 6m42s
- Cost: $0.15
- Fresh input tokens: 279479
- Cache read tokens: 3583960
- Cache write tokens: 0
- Output tokens: 33712

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 3897151 | $0.15 |

## Phases

### Phase 1: Add the repository update path

Tasks:

- [x] Add and register `good-vibes update [--harness claude]`, refresh only managed agent instructions and repo skills, preserve project-owned files, and cover replacement, legacy migration, linking, no-harness, idempotence, and errors through the CLI harness.
- [x] Docs: document the update path and its overwrite/preservation contract in `docs/reference/commands.md` and `docs/guides/getting-started.md`, refresh generated command tables and indexes, and run the full checks.

Phase totals: 2 checkpoints, 5m46s, $0.11, 3239293 input / 24947 output / 3045770 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add and register `good-vibes update [--harness claude]`, refresh only managed agent instructions and repo skills, preserve project-owned files, and cover replacement, legacy migration, linking, no-harness, idempotence, and errors through the CLI harness.

- Added `good-vibes update [--harness claude]` in `internal/cli/init.go` and registered it in the setup group.
  `runUpdate` refreshes the managed AGENTS.md block, migrates legacy bare skills, replaces repo skills, and optionally
  relinks the selected harness. It never calls the config, lint-config, high-level-doc, site, ignore-file, or directory
  writers.
- Generalized `writeSkills` with a refresh choice. Init keeps create-or-skip. Update uses `refreshFileBytes`, which
  reports `created`, `updated`, or `unchanged` and returns read/write errors with the path.
- Update's writer runs with forced replacement so migration and `--harness` relink an existing harness entry instead of
  skipping it.
- Added `internal/cli/update_test.go` through the CLI harness: byte-for-byte preservation of project-owned files,
  stale agent block and skill replacement, legacy migration to the latest prefixed skill, harness relinking and
  no-harness behavior, idempotence, missing-skill creation, invalid-harness failure before writes, and skill read
  errors.
- The existing init and `--force` test suites are unchanged and still pass.

### Task 2: Docs: document the update path and its overwrite/preservation contract in `docs/reference/commands.md` and `docs/guides/getting-started.md`, refresh generated command tables and indexes, and run the full checks.

- Added an `update` paragraph to `docs/reference/commands.md` covering its refresh set, `created`/`updated`/`unchanged`
  reporting, legacy migration, the replaced hand edits, the byte-for-byte preserved project files, and the optional
  `--harness claude` relink.
- Added an "Update an existing repo" section to `docs/guides/getting-started.md` with the command, the same
  overwrite/preservation contract, and the harness flag.
- Regenerated the generated setup command table, which now lists `good-vibes update [--harness <name>]`, and refreshed
  the docs indexes; no other generated output changed.
- Ran `golangci-lint run ./... --fix`, `go test ./...`, the embedded-mod check, `docs generate --check`, `docs lint`,
  `docs fences`, and `good-vibes check update-command`; all pass.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/guides/docs-site.md — still true: it covers `init --site` and `init --force` skipping generator files. The diff changes neither; `update` never writes site files. (claude@claude-sonnet-5-5)
