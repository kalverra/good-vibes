---
slug: implement-prechecks
run: 20261124-211532-implement-prechecks
outcome: done
generated: 2026-11-24T21:34:51Z
---

# Run summary: implement-prechecks

## Outcome

- Status: done
- Branch: implement-prechecks
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 2
- Checkpoints: 3
- Duration: 16m26s
- Cost: $0.55
- Fresh input tokens: 284340
- Cache read tokens: 11980520
- Cache write tokens: 77252
- Output tokens: 65428

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 952378 | $0.33 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 11455162 | $0.22 |

## Phases

### Phase 1: Gate single sessions with layered pre-checks

Tasks:

- [x] Add named `implement.pre_checks` config with user/project merging, same-name overrides, `disabled`, timeout validation, and the sequential readiness runner with aggregated failures. Wire it into single-session implement before harness resolution and `MarkStarted`, with tests for merging, validation, pass, failure, timeout, cancellation, and the unchanged proposal status. Add the `Pre-check` term to `GLOSSARY.md`; update `docs/reference/config.md` and `docs/concepts/implement-sessions.md`; amend `ARCHITECTURE.md`'s **Entry and flow** and **Config layering** sections for the new implement responsibility and config consumer.

Phase totals: 1 checkpoints, 6m49s, $0.12, 7016708 input / 31597 output / 6873652 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add named `implement.pre_checks` config with user/project merging, same-name overrides, `disabled`, timeout validation, and the sequential readiness runner with aggregated failures. Wire it into single-session implement before harness resolution and `MarkStarted`, with tests for merging, validation, pass, failure, timeout, cancellation, and the unchanged proposal status. Add the `Pre-check` term to `GLOSSARY.md`; update `docs/reference/config.md` and `docs/concepts/implement-sessions.md`; amend `ARCHITECTURE.md`'s **Entry and flow** and **Config layering** sections for the new implement responsibility and config consumer.

- Added `implement.pre_checks.<name>` with `run`, `remedy`, optional `timeout` (default `10s`), and `disabled`. Names,
  required fields, and timeouts validate at load; layers merge by name so a project entry overrides only the leaves it
  sets. Added an embedded defaults example and the generated config-key row.
- Added `implement.RunPreChecks`, a sequential runner with an injectable exec seam. It sorts enabled checks, runs
  `sh -c` from the project root with the process environment, keeps going after failures, gives each check its own
  timeout, and returns one report with output and remedies. Caller cancellation returns the cancellation.
- Wired the runner into `runSingle` after `Prepare` and before harness resolution or `MarkStarted`, so a failed check
  leaves the proposal `designed`. `--print` still runs no command.
- Added tests for config merging, partial overrides, `disabled`, validation, runner ordering, pass, aggregated failure
  formatting, working directory and environment inheritance, timeout, cancellation, the single-session pass/fail paths,
  `--print`, and `config show --origin`.
- Added the `Pre-check` glossary term and updated `ARCHITECTURE.md`, `docs/reference/config.md`, and
  `docs/concepts/implement-sessions.md`. The config reference budget rose from 850 to 900 lines to hold the new section.

### Phase 2: Gate orchestrated starts and resumes

Tasks:

- [x] Run the same pre-checks in `orchestrate.Start` after repo and dependency gates and before the run claim, using an injected execution seam. Test new-start and resume pass/failure, no new record or worktree on failure, an unchanged saved run on failed resume, dependency-gate ordering, exactly one execution per attempt, and no execution under `--print`. Update `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` with the start/resume and print behavior.

Phase totals: 2 checkpoints, 8m42s, $0.41, 4951286 input / 28344 output / 4758996 cache read / 77252 cache write tokens

Checkpoints: task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Run the same pre-checks in `orchestrate.Start` after repo and dependency gates and before the run claim, using an injected execution seam. Test new-start and resume pass/failure, no new record or worktree on failure, an unchanged saved run on failed resume, dependency-gate ordering, exactly one execution per attempt, and no execution under `--print`. Update `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` with the start/resume and print behavior.

- Added `PreCheckExec` to `orchestrate.Options` and called `implement.RunPreChecks` in `Start` after the repository and
  dependency gates and before `NewStore`, the run claim, the record, and worktree setup.
- Starts and resumes now run the current merged user and project checks; a failure creates no record or worktree and
  leaves a resumed run's saved state, worktree, and stop reason untouched.
- Added orchestration tests for start pass/failure, resume pass/failure, no new record or worktree, unchanged saved
  state, dependency ordering, and one execution per attempt. Added CLI tests proving start and resume `--print` run no
  check.
- Documented start, resume, and print behavior in `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none
