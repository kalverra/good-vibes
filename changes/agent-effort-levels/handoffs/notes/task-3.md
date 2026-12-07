# Task 3: Wire role effort through turns, implement, and consult

## Done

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

- An effort change on a role now changes `Roles`, clears its saved sessions, and makes the hosted runner restart the
  live agent because the runner already compares `Request.Effort`.

## Next-phase notes

- Phase 2 should read and write `orchestrate.Role.Effort` directly. `harness.SupportsEffort` is the gate for showing and
  cycling effort; switching to `agy` must clear it.
- `OpencodeInteractiveEffortWarning` exists but no UI surfaces it yet; the model picker or dashboard should show it when
  an OpenCode role has an effort in interactive mode.
- The single-session start choice still names only the default harness, so role effort there is effective when a
  selection supplies it (for example a picker or injected preview); `--effort` is the normal single-session path.

## Commit

feat(orchestrate): wire role effort into every turn

Role effort was parsed and saved but never reached most harness requests, so a configured `#<effort>` only affected
final review and consult. Forward it through all turns, pre-warmed spares, single-session implement, and consult so a run
can ask different agents for different reasoning levels.
