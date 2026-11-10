# Phase 1 handoff

## Done

- Added `TestNoInitLoop` in `internal/cli/noinit_test.go`. It runs `propose`, `check`, `accept`, `design` (scaffold and
  confirm), `check`, `docs lint`, `docs index`, `implement --print`, and `done` in a temp `git init` repo with no
  `good-vibes.toml`, `changes/`, `docs/`, `AGENTS.md`, or `.agents/`. It asserts every write stays under `changes/` or
  `docs/`, and the repo gains no config or agent files.
- Proved bare `implement --print` and the `docs` commands work from embedded defaults. No gap needed the bare note, so
  `internal/templates/files/guide/bare.md` stays empty.
- Fixed one small gap: the implement prompt now points at `good-vibes guide implement` when the repo has no
  `.agents/skills/implement/SKILL.md`, so a bare session can still learn the rules.
- Added `good-vibes guide [step]` in `internal/cli/guide.go`: the overview renders `agents.md` with `Data.Guide`, a step
  prints `SkillBody`, an unknown step fails and lists the valid ones, a repo skill adds a precedence line, and a bare
  repo appends `guide/bare.md` when it is non-empty.
- Added `Data.Guide` and the conditional first paragraph in `agents.md`; the `init` block keeps the old wording.
- Added `SkillBody` and `TemplateBare` in `internal/templates`, plus the `guide/bare.md` golden.
- Added the root help line, put `guide` in the flow group, and updated `docs/reference/commands.md` and
  `docs/guides/getting-started.md` with the command and the no-init path.
- Tests cover the overview, every step, the unknown step, the override line, the unchanged `init` block, the root help,
  and the `agents.md` fork.

## Deviations

- The verification section asks for a test that a non-empty `bare.md` is appended. The file is empty because Phase 1
  found no gap, so the guide tests only assert that a bare repo gets no extra note. A future non-empty note has no test
  that proves it is appended.
- `internal/cli/herdr_test.go` now sets `PATH` to an empty temp dir in each test. This is unrelated to the change but
  was needed for a hermetic suite: `herdr setup` validates the installed mod by running `herdr-app` when it is on
  `PATH`, so a developer machine with the tool installed can fail the test. No product code changed.

## Open issues

- `guide` checks for a repo skill with an inline `os.Stat` plus `projectDir` + `gitx.New(dir).IsRepo()`. Phase 2 should
  extract the `hasRepoSkill(dir, step)` helper and use it in both `guide` and the next-step hints.
- `guide` outside a git repo skips both notes. Only the in-repo override path is tested.
- The no-init test covers the loop but not `skills install` or hints; those arrive in Phase 2.

## Next-phase notes

- `TestInitAgentsBlockUnchanged` locks the `AGENTS.md` block to the `Guide: false` render. Keep it passing when adding
  hints or install code.
- `guide/bare.md` and its golden are empty files; the golden test renders every embedded template, so keep the empty
  file instead of deleting it.
- The bare prompt wording lives in `internal/implement/prompt.go`; reuse the same `guide <step>` phrasing in hints.

## Files touched

- `docs/guides/getting-started.md`
- `docs/reference/commands.md`
- `internal/cli/cli.go`
- `internal/cli/guide.go`
- `internal/cli/guide_test.go`
- `internal/cli/herdr_test.go`
- `internal/cli/noinit_test.go`
- `internal/implement/prompt.go`
- `internal/templates/files/agents.md`
- `internal/templates/files/guide/bare.md`
- `internal/templates/templates.go`
- `internal/templates/templates_test.go`
- `internal/templates/testdata/golden/guide/bare.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: docs 100ms; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 1
