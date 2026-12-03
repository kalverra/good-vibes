# Task 3: Add the gate step and the `auto_fix` key

## Done

- Added `fix.WithFix`, which prepends a `gv-fix` fixing check ahead of a gate's own checks. A turn runs
  `good-vibes fix --fast --no-checks`; the final gate runs the full `good-vibes fix --no-checks`. The check covers the
  docs root, the change folder, `**/*.md`, `rumdl.toml`, and `good-vibes.toml`.
- Added `implement.verify.auto_fix`, default `true`, to `VerifyConfig`, its clone, and the embedded defaults. The
  per-turn, final, and resync gates read it through one `runner.withFix` helper, and `good-vibes verify` applies the same
  wrapper before selecting checks.
- A project check named `gv-fix` keeps its own; a check named `fix` does not suppress the built-in. An empty per-turn
  gate still gets the check, while an empty final gate stays empty so the wrapper never turns verify on for a review-only
  gate.
- Added a source-run `gv-fix` check to this repo's per-turn and final gates, and a comment naming the step and the key to
  the `init` config template.
- Tests cover the empty per-turn gate, the empty final gate, the final-gate form, the by-name override, a check named
  `fix`, the default and per-gate `auto_fix` values, and the runner's master-switch behavior. Docs: the gate paragraph in
  `docs/concepts/orchestrated-runs.md`, the generated config-key rows, and the `Gate` glossary entry.

## Deviations

- `VerifyConfig` is shared by `implement.verify` and `implement.final.verify`, so the new field also creates
  `implement.final.verify.auto_fix`. `implement.verify.auto_fix` stays the master switch; the final key can turn the step
  off for the final gate alone.
- Loop tests in `internal/orchestrate` and the orchestrated tests in `internal/cli` set `auto_fix = false`, because their
  fake checks do not provide the installed `good-vibes` binary the built-in would call. The new tests turn it back on.
- This repo defines `gv-fix` in both the per-turn and final gates. Defining it only in `implement.verify` would leave the
  final gate calling the installed binary, which is the reason the repo runs its own checks from source.

## Open issues

None.

## Next-phase notes

- `--stage` is still missing. `changedPaths` in `internal/cli/fix.go` is the seam that must switch to the staged set when
  the flag is added.
- The three hook snippets still run only `good-vibes check --fast`; the next task adds `fix --fast --stage` ahead of it.
- `withFix` reads `auto_fix` from live config, not from the saved final verify. A risk-level `final.verify` overlay
  therefore keeps the current switch instead of silently resetting it, which is the behavior the saved gate checks do not
  need.
- The built-in check calls `good-vibes` from `PATH`. A run started by a newer binary than the one installed fails that
  row with an unknown-command error; a project can override it with its own `gv-fix`, as this repo does.

## Commit

Run a built-in fix check in every gate

A gate turn read Markdown and derived docs before anything rewrote them, so a worker saw drift its own turn had
introduced. The wrapper now prepends gv-fix, with a fast form on turns and the full form at the final gate, and
implement.verify.auto_fix turns it off for both.
