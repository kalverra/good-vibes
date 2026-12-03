# Phase 2: Phase 2: Run it in the gate and the hooks, and reach every repo

## Done

### Task 3: Add `fix.WithFix` with the `gv-fix` check, the `implement.verify.auto_fix` key, and the calls in the per-turn, final, and resync gates and in `good-vibes verify`. Tests cover an empty per-turn config that still gets the check, an empty final gate that stays empty, the by-name override, the final-gate form, and `auto_fix = false`. Add a `gv-fix` check to this repo's `good-vibes.toml` that runs from source, and one comment in the `init` config template that names the step and the key. Docs: the gate paragraph of `docs/concepts/orchestrated-runs.md`, the key through `defaults.toml` comments and `good-vibes docs generate`, and a line in the `Gate` glossary entry that the binary may prepend a built-in fixing check.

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

### Task 4: Add `--stage` and change the three hook snippets to run `good-vibes fix --fast --stage` before `good-vibes check --fast`, with tests for the restage rule, including a moved ADR, and the snippet templates. Docs: `What runs when` and the Markdown paragraph in `docs/guides/git-hooks.md`.

- Added `fix.Stager`, which records unstaged edits before a run and stages the writes it may take: a derived
  file, or a path that was already staged or clean. It leaves a partially staged file alone, prints `left unstaged`, and
  keeps both sides of a moved ADR out when the source held unstaged work.
- Added `gitx.StagedFiles`, `gitx.UnstagedFiles`, and `gitx.StagePaths`. `fix --stage` now scopes the Markdown and
  configured-fixer steps to the staged set through `changedPaths`.
- Changed all three hook snippets to run `good-vibes fix --fast --stage` before `good-vibes check --fast`, replacing the
  separate `rumdl check --fix` command because the fix step owns that rewrite and staging.
- Tests cover a clean write and a derived file staged while an unstaged edit is left, both sides of a clean move staged,
  both sides of an unstaged move left, and every snippet ordering fix before the fast check.
- Docs: updated `What runs when` and the Markdown paragraph in `docs/guides/git-hooks.md`, the matching Markdown guide
  bullets, and the `fix` and `hooks print` paragraphs in `docs/reference/commands.md`.

### Task 5: Make `update` print the hook notice for a manager file that runs `good-vibes check` without `good-vibes fix`, and end `init` with the `hooks print` pointer, with tests for each file format, a file that already runs `fix`, a repo with no manager file, and `update` leaving every project-owned file byte for byte. Update the implement, docs, propose, design, and configure skills in `internal/templates/files/skills/`: run `good-vibes fix` before `good-vibes check <slug>`, leave `llms.txt` to it, and do not add a second docs-index or Markdown fixer. Docs: the `init` and `update` paragraphs of `docs/reference/commands.md` and the `update` help text.

- Added `hookNotices`, which reads `lefthook.yml`, `.lefthook.yml`, `.pre-commit-config.yaml`, and `.husky/pre-commit`.
  A file that runs `good-vibes check` without `good-vibes fix` gets one line naming the file and its
  `good-vibes hooks print <manager>` command; `update` writes nothing.
- `init` now ends with `Optional: good-vibes hooks print`, and the `update` help text explains the notice and that the
  file stays untouched.
- The implement, docs, propose, and design skills run `good-vibes fix` before `good-vibes check <slug>` and leave
  `docs/llms.txt` to it. The configure skill says the built-in `gv-fix` step owns Markdown and the docs index, so it must
  not add a second fixer.
- Tests cover all four manager file paths, a file that already runs `fix`, a foreign manager file, a repo with no
  manager file, and byte-for-byte survival of every project-owned file, including a stale hook. A template test pins the
  skill order and the index hand-off.
- Docs: the `init` and `update` paragraphs of `docs/reference/commands.md`. The repo's own `.agents/skills` copies were
  refreshed through `good-vibes update`.

## Deviations

### Task 3

- `VerifyConfig` is shared by `implement.verify` and `implement.final.verify`, so the new field also creates
  `implement.final.verify.auto_fix`. `implement.verify.auto_fix` stays the master switch; the final key can turn the step
  off for the final gate alone.
- Loop tests in `internal/orchestrate` and the orchestrated tests in `internal/cli` set `auto_fix = false`, because their
  fake checks do not provide the installed `good-vibes` binary the built-in would call. The new tests turn it back on.
- This repo defines `gv-fix` in both the per-turn and final gates. Defining it only in `implement.verify` would leave the
  final gate calling the installed binary, which is the reason the repo runs its own checks from source.

### Task 4

- Staging lives in a `fix.Stager` created before `Run`, not in `Options.Stage`. It needs a pre-run snapshot of unstaged
  edits, and only the `adr-folders` step knows which new path pairs with a removed one.
- The derived set for staging is the `index` step's written paths, because `fix.IsDerived` arrives in Phase 3. The two
  must agree once that phase lands.
- The snippets drop their standalone `rumdl check --fix` line. `fix --fast --stage` runs the same rumdl pass over the
  staged set and stages the result, so keeping both would run the formatter twice.

## Open issues

None.

## Next-phase notes

### Task 3

- `--stage` is still missing. `changedPaths` in `internal/cli/fix.go` is the seam that must switch to the staged set when
  the flag is added.
- The three hook snippets still run only `good-vibes check --fast`; the next task adds `fix --fast --stage` ahead of it.
- `withFix` reads `auto_fix` from live config, not from the saved final verify. A risk-level `final.verify` overlay
  therefore keeps the current switch instead of silently resetting it, which is the behavior the saved gate checks do not
  need.
- The built-in check calls `good-vibes` from `PATH`. A run started by a newer binary than the one installed fails that
  row with an unknown-command error; a project can override it with its own `gv-fix`, as this repo does.

### Task 4

- Task 5 should treat the lefthook commands `good-vibes-fix` and `good-vibes-check` as the managed hook shape when it
  detects a file that runs `good-vibes check` without `good-vibes fix`.
- The `update` notice and the hook snippets must keep saying `fix --fast --stage` before `check --fast`; the template
  test pins the order and the absence of the old rumdl line.
- Phase 3 should replace the `index`-step derived set in `Stager.Stage` with `fix.IsDerived` so both rules share one
  predicate.

### Task 5

- `hookNotices` matches the literal commands `good-vibes check` and `good-vibes fix`. A future wrapper that hides either
  command inside another tool will need a broader match.
- Phase 3 still owns `fix.IsDerived` and the merge-time regeneration; this task leaves the `Stager` derived set on the
  index step's written paths.
- The `update` notice keeps saying `fix --fast --stage` before `check --fast`; the hook template test still pins that
  order.

## Files touched

- `.agents/skills/gv-configure/SKILL.md`
- `.agents/skills/gv-design/SKILL.md`
- `.agents/skills/gv-docs/SKILL.md`
- `.agents/skills/gv-implement/SKILL.md`
- `.agents/skills/gv-propose/SKILL.md`
- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/git-hooks.md`
- `docs/guides/markdown.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `good-vibes.toml`
- `internal/cli/cli_test.go`
- `internal/cli/fix.go`
- `internal/cli/hooknotice.go`
- `internal/cli/implement_test.go`
- `internal/cli/init.go`
- `internal/cli/land_test.go`
- `internal/cli/update_test.go`
- `internal/cli/verify.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/fix/stage.go`
- `internal/fix/stage_test.go`
- `internal/fix/withfix.go`
- `internal/fix/withfix_test.go`
- `internal/gitx/gitx.go`
- `internal/orchestrate/agent_verify_test.go`
- `internal/orchestrate/autoclose_test.go`
- `internal/orchestrate/checks_internal_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/policy_test.go`
- `internal/orchestrate/resync.go`
- `internal/orchestrate/run_test.go`
- `internal/templates/files/config.toml`
- `internal/templates/files/hooks/husky.sh`
- `internal/templates/files/hooks/lefthook.yml`
- `internal/templates/files/hooks/pre-commit.yaml`
- `internal/templates/files/skills/configure/SKILL.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/files/skills/implement/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: lint changed: internal/cli/update_test.go, markdown 0s, test 1m49.8s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
