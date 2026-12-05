---
slug: personal-checks
run: 20261205-002356-personal-checks
outcome: done
generated: 2026-12-05T02:11:34Z
---

# Run summary: personal-checks

## Outcome

- Status: done
- Branch: personal-checks
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 29m38s
- Cost: $1.55
- Fresh input tokens: 700506
- Cache read tokens: 30183682
- Cache write tokens: 253864
- Output tokens: 156218

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 2381521 | $1.00 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 28912749 | $0.55 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 13m40s | 46% |
| Worker commands | 7m15s | 24% |
| Worker other | 1m24s | 5% |
| Gate checks | 4m0s | 13% |
| Review | 1m52s | 6% |
| Other | 1m27s | 5% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go run ./cmd/good-vibes verify test-runs` | other | 1 | 1m10s |
| `go test ./internal/config/ ./internal/orchestrate/ ./internal/cli/ ./internal/tui/` | test | 1 | 1m0s |
| `go test ./internal/orchestrate/ ./internal/cli/` | test | 1 | 52s |
| `go test ./... -count=1` | test | 1 | 51s |
| `go run ./cmd/good-vibes verify lint` | other | 5 | 42s |

Duplicate work:

- `go test ./internal/orchestrate/ ./internal/cli/`: 1 run, 52s; the gate ran `test-runs` 3 times, 3m27s.
- `go test -short ./...`: 2 runs, 35s; the gate ran `test` 4 times, 1m42s.
- `go run ./cmd/good-vibes docs generate --check`: 1 run, 1s; the gate ran `docs-generated` 2 times, 8s.
## Phases

### Phase 1: Keep local checks private and visible to workers

Tasks:

- [x] Add `gitx.Repo.EnsureExcluded` and call it from `implement` before a session or run starts, not on `--print`, with `/.good-vibes/` and `/good-vibes.local.toml` prefixed by the project's path in the repo. A write error is a warning. Test it in scratch repos: no `init`, already ignored, tracked local file, subdirectory project, repeat call. Change the local layer line in `docs/concepts/configuration.md` to say it is kept out of git by `.gitignore` after `init`, or by `info/exclude` when `implement` starts.
- [x] Add `config.Options.LocalDir` and set it in `verify` only when the worktree belongs to a run, to the main checkout's project dir. Test that `verify <name>` in a run worktree runs a check defined only in the main checkout's local file, and that `config show` there shows no local values.

Phase totals: 2 checkpoints, 10m43s, $0.21, 8638762 input / 55537 output / 8336594 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `gitx.Repo.EnsureExcluded` and call it from `implement` before a session or run starts, not on `--print`, with `/.good-vibes/` and `/good-vibes.local.toml` prefixed by the project's path in the repo. A write error is a warning. Test it in scratch repos: no `init`, already ignored, tracked local file, subdirectory project, repeat call. Change the local layer line in `docs/concepts/configuration.md` to say it is kept out of git by `.gitignore` after `init`, or by `info/exclude` when `implement` starts.

- Added `gitx.Repo.EnsureExcluded`, which appends repo-root-relative entries to `<common>/info/exclude` only when git
  neither ignores nor tracks them. Repeat calls add nothing and the file is not rewritten.
- `implement` now calls it before a session or an orchestrated run, but not for `--print`. Entries are prefixed with the
  project's path inside the repo, so a project in a subdirectory hides only its own run state.
- A failed exclude write prints a warning and the session or run still starts. A directory that is not a git repository
  is skipped silently.
- Covered no-init, already-ignored, tracked local file, repeat-call, and subdirectory cases in `internal/gitx`, plus
  session, orchestrated-run, and `--print` behavior in `internal/cli`.
- Updated the local layer line in `docs/concepts/configuration.md`.

### Task 2: Add `config.Options.LocalDir` and set it in `verify` only when the worktree belongs to a run, to the main checkout's project dir. Test that `verify <name>` in a run worktree runs a check defined only in the main checkout's local file, and that `config show` there shows no local values.

- Added `config.Options.LocalDir`. When set, `Load` reads `good-vibes.local.toml` from that folder while the user and
  project layers still come from `Dir`, and the local origin keeps the plain file name.
- `verify` sets it only when `verifyTarget` finds a run that owns the worktree. `localDir` is the main checkout's
  project folder that the run store already resolved, and every other command still loads from its own directory.
- Added `command.loadFromLocal`; `loadFrom` delegates to it with no local override, so existing callers are unchanged.
- Tests cover the config layer swap and a run worktree: `verify local-only` runs a check defined only in the main
  checkout's local file, and `config show` in the same worktree shows neither the local check nor a local `change.dir`.

### Phase 2: Lead people to the private path

Tasks:

- [x] Add the `adopted` argument to `GateChecksProblem` with the local-file remedy, add `Loaded.ChecksFrom`, print the `checks from` line in `--print`, and show it on the start screen. Update the `--print` text in `internal/cli/reference.go`, the `project checks` row in `docs/concepts/orchestrated-runs.md`, and the refusal paragraph in `docs/guides/getting-started.md` to lead with `good-vibes.local.toml` for an un-adopted repo.
- [x] Change step 1 of `internal/templates/files/skills/configure/SKILL.md` to pick `good-vibes.toml` when it exists and `good-vibes.local.toml` when it does not, and to name the written file in the report. Refresh the repo's managed `gv-configure` copy so `good-vibes check` reports no drift.

Phase totals: 3 checkpoints, 18m20s, $1.33, 22309122 input / 96719 output / 21674722 cache read / 253864 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the `adopted` argument to `GateChecksProblem` with the local-file remedy, add `Loaded.ChecksFrom`, print the `checks from` line in `--print`, and show it on the start screen. Update the `--print` text in `internal/cli/reference.go`, the `project checks` row in `docs/concepts/orchestrated-runs.md`, and the refusal paragraph in `docs/guides/getting-started.md` to lead with `good-vibes.local.toml` for an un-adopted repo.

- `GateChecksProblem` now takes `adopted`. An un-adopted repo gets a remedy that leads with `good-vibes.local.toml`; an adopted repo keeps the old `gv-configure` remedy. `StartChoice` carries the flag, and the built-in `project checks` check derives it from `Options.ProjectDir`.
- Added `config.HasProjectFile` and `Loaded.ChecksFrom`, which reports the distinct origins of the non-empty verify and final lists.
- `implement --print` writes `checks from <layer>: <files>` after the final plan, or `checks none`, using the default choice's effective final config so a risk overlay reports its source file. The start screen shows the same line beside the gate warning.
- Updated the `--print` reference text, the `project checks` row in the orchestrated-runs concept, and the refusal paragraph in the getting-started guide.
- Tests cover both remedies, the source line for local-only, project-only, and both files, and the screen header line. A new CLI test runs `--print` in a repo with no `good-vibes.toml`, checks the local-file remedy, then adds a local check and checks the source line.

### Task 4: Change step 1 of `internal/templates/files/skills/configure/SKILL.md` to pick `good-vibes.toml` when it exists and `good-vibes.local.toml` when it does not, and to name the written file in the report. Refresh the repo's managed `gv-configure` copy so `good-vibes check` reports no drift.

- Step 1 of the configure skill now edits `good-vibes.toml` when it exists and otherwise writes
  `good-vibes.local.toml` without creating the project file.
- The skill's flowchart and final report name the file that was chosen and written.
- Refreshed `.agents/skills/gv-configure/SKILL.md` with `good-vibes update`, so `good-vibes check` reports no managed
  drift.
- Regenerated `docs/reference/commands.md` so its generated region matches the `--print` text from Task 3.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/implement-sessions.md — updated
- docs/guides/agent-access.md — still true: it calls `configure` "the setup skill" and lists `gv-configure` as a stub for project setup. The diff only changes step 1 of that skill (pick `good-vibes.toml` or `good-vibes.local.toml`) and the report line. The doc does not describe what the skill writes, and the stub, `guide`, and version-stamp rules it covers are unchanged. (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: the `form.go` change adds one muted `checks from ...` line to the start-screen header beside the `⛔` gate line. This guide covers the Herdr panel, run wall, and telemetry, and never describes the TUI start screen header. The start-screen `⛔` and source line are documented in getting-started.md and commands.md, both of which the change updated. (docs:claude@claude-sonnet-5-5)
