# Phase 1: Phase 1: Role effort parsing, resolution, and adapter forwarding

## Done

### Task 1: Export shared effort-level validation (`low`, `medium`, `high`, `xhigh`, `max`) in…

- Exported `config.EffortLevels` and `config.ValidateEffort` and routed config validation through them.
- Added `Effort` to `orchestrate.Role` with `#<effort>` parsing in `ParseRole` and formatting in `Role.String`.
- Added `Effort` to `feed.Role` and copied it from resolved worker and reviewer roles.
- Added tests for role parsing (valid, invalid, and empty suffixes), formatting, effort equality, reviewer deduplication, JSON round-trips, feed output, and shared config validation.

### Task 2: Add `harness.SupportsEffort` and forward `Request.Effort` in `internal/harness`: map…

- Added `harness.SupportsEffort`, true for `claude`, `opencode`, and `generic`, false for `agy` and unknown names.
- OpenCode batch maps `Request.Effort` onto `--model <model>#<effort>`, falls back to `OpencodeDefaultModel` when the role names no model, warns when no model is available, and leaves a model id that already names a variant alone. Interactive mode warns that effort is ignored.
- Added `{effort}` to the generic adapter's placeholders; Claude keeps its `--effort`; Antigravity still ignores separate effort and relies on its model slugs.
- Added adapter tests for batch and interactive OpenCode effort, default-model resolution, missing-model and existing-variant cases, generic `{effort}` (set and empty), Antigravity ignoring effort, and `SupportsEffort`.

### Task 3: Wire `Role.Effort` through every orchestrated turn builder (worker, task/phase…

- Added `roleEffort` and a `turnRequest` fallback so worker, task/phase reviewer, handoff reviewer, final worker, final
  reviewer, final docs pass, docs re-ask, and close-out turns send their role's effort; final reviewers fall back to
  `implement.final.effort`, and `warmRole` pre-warms with the role's effort.
- Added `--effort` to `good-vibes implement` for a single session, with `--effort` winning over the selected role's
  effort. An orchestrated run, resume, or orchestrated `--print` rejects it with a message pointing at `#<effort>` on
  roles.
- Made `good-vibes consult` resolve effort as `--effort` > role `#<effort>` > `plan.advisor_effort`, and routed its
  check through `config.ValidateEffort`.
- Updated `internal/config/defaults.toml` comments and the implement session, orchestrated run, config, and command
  references for role effort syntax and adapter forwarding.
- Added orchestrator tests for per-turn effort, the final effort fallback, warm spares, and a resume that changes only a
  role's effort, plus CLI tests for single-session effort precedence, the orchestrated rejection, level validation, and
  consult precedence.

## Deviations

None.

## Open issues

### Task 3

- An effort change on a role now changes `Roles`, clears its saved sessions, and makes the hosted runner restart the
  live agent because the runner already compares `Request.Effort`.

## Next-phase notes

### Task 1

- Effort is parsed and stored only; no turn builder or adapter reads it yet, so `Request.Effort` still comes from the existing final-gate and consult paths.
- `Role.String()` includes `#<effort>`, which makes same-model reviewers at different efforts distinct in validation and equality. Phase 2 UI can rely on that when labeling mixed buffers.
- `config.EffortLevels` is an exported mutable slice. Treat it as read-only; use `config.ValidateEffort` for checks.

### Task 2

- Turn builders can now set `harness.Request.Effort` from `Role.Effort`; the adapters forward it without further plumbing.
- The TUI still renders OpenCode interactive model warnings through `OpencodeInteractiveModelWarning`. The UI task should also surface `OpencodeInteractiveEffortWarning` when a role has an effort in interactive mode.
- `OpencodeDefaultModel` reads the process environment in the adapter, matching its existing behavior; callers with a custom environment are unaffected because the adapter resolves the fallback itself.

### Task 3

- Phase 2 should read and write `orchestrate.Role.Effort` directly. `harness.SupportsEffort` is the gate for showing and
  cycling effort; switching to `agy` must clear it.
- `OpencodeInteractiveEffortWarning` exists but no UI surfaces it yet; the model picker or dashboard should show it when
  an OpenCode role has an effort in interactive mode.
- The single-session start choice still names only the default harness, so role effort there is effective when a
  selection supplies it (for example a picker or injected preview); `--effort` is the normal single-session path.

## Files touched

- `docs/concepts/implement-sessions.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/changes/human-led-planning.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/consult.go`
- `internal/cli/consult_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/harness/generic.go`
- `internal/harness/harness.go`
- `internal/harness/harness_test.go`
- `internal/harness/opencode.go`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/roles.go`
- `internal/orchestrate/roles_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/turn.go`
- `internal/orchestrate/warm.go`
- `internal/orchestrate/warm_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: gv-fix 600ms, lint 3.3s, markdown 200ms, test 1m47.8s, test-runs 2m5.1s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 1
