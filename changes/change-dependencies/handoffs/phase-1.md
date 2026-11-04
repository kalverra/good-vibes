# Handoff: Phase 1 — Resolve and check dependencies

## Done

- `change.Meta` now has `DependsOn []string` with `yaml:"depends_on,omitempty"`, so strict front matter parsing
  accepts the key.
- `Config.DecisionsDir(projectDir)` returns the ADR folder and whether a `decision` doc type exists. `done.go` uses
  it instead of duplicating the docs type lookup and path join.
- Added `internal/change/depends.go`:
  - `Dependencies`, `Dependency`, and `NewDependencies`.
  - `Resolve` returns entries in `depends_on` order.
  - `Unmet` keeps entries where `Met()` is false.
  - `Problems` reports invalid slugs, duplicates, self-dependencies, missing changes, rejected changes, and cycles.
  - `Met()` is true for an ADR or `status: done`; every other active status is unmet.
  - An active change folder wins over a stale ADR for the same slug.
  - Cycle search walks `depends_on` across active, unfinished changes only, and reports paths such as `a -> b -> a`.
- `check.Change`, `check.Changes`, and `check.All` take a `change.Dependencies`. `check.Change` appends a `depends`
  finding (severity error) for each problem. `good-vibes check <slug>` and `good-vibes check` build the resolver from
  the configured changes and decisions folders. A valid but unfinished dependency is not a finding.
- `good-vibes propose` accepts `--depends-on a,b`, trims and validates the slugs, and writes
  `depends_on: [a, b]` into the scaffolded front matter. The key is omitted when the list is empty.
- `docs/concepts/change-lifecycle.md` documents the proposal front matter and `depends_on`. `docs/reference/commands.md`
  documents `propose --depends-on` and the `depends` check rule.
- Tests cover resolution for every active status, ADR-closed dependencies, missing slugs, stale ADR plus active folder,
  no decision type, rejected dependencies, list order, `Unmet`, and every `Problems` case including two- and
  three-change cycles. CLI tests cover propose output, omitting the key, a missing dependency, and a cycle, including
  that `check b` reports only `b`'s problems.

## Deviations

- `propose --depends-on` validates each slug immediately, so an invalid slug fails before the proposal is written. The
  design only said the flag writes the list. Existence is still not required; a slug that does not exist yet is
  accepted and `check` reports it later.
- The cycle problem is prefixed with `dependency cycle: ` before the path. The design showed the path as the reported
  value; the prefix makes the message read correctly alongside the other `depends` findings.
- `good-vibes.toml` in this branch shows the staged `[implement.verify]` schema change. The branch base predates that
  migration on `main`; the staged file matches `main` and is unrelated to dependency logic.

## Open issues

- Phase 2 must build `CheckDependencies` from the main project directory, not a run worktree. `Dependency.Status` is
  empty for both closed and missing entries; use `Missing()` to distinguish them, and `Closed` to detect an ADR.
- Without a `decision` doc type, `DecisionsDir` returns `false` and the resolver receives `""`. Closed dependencies
  then read as missing, which matches `done` refusing to run without that doc type. `check` will report them.
- `check.All` uses `opts.ProjectDir` for the decisions folder. Today only the CLI calls it. If a run path starts calling
  it from a worktree, a dependency closed on main will look missing; that caller must pass the main tree.
- Cycle output starts at the slug being checked, so `check a` reports `a -> b -> a` while `check b` reports
  `b -> a -> b`. Tests should assert the path for the slug under check rather than one fixed string.
- Status output does not show waiting changes yet. That is phase 2.

## Next-phase notes

- `implement.CheckDependencies` can construct
  `change.NewDependencies(change.NewStore(cfg.ChangesDir(projectDir)), decisionsDir)` and call `Unmet(meta)`. Render
  `Status` for active entries and `(not found)` when `Missing()` is true.
- `--print` can call `Unmet` directly to emit `waits on:` lines without stopping the run.
- `Met()` already handles both `done` and ADR-closed dependencies, so the gate should not re-implement those rules.
- The existing `depends_on` docs sections are the place to extend with the implement gate and the `waits on:` behavior.
- The `[implement.verify]` config in this tree already supports quick per-package checks, so phase 2 can keep using the
  quick lint and test commands while iterating.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/reference/commands.md`
- `good-vibes.toml`
- `internal/change/depends.go`
- `internal/change/depends_test.go`
- `internal/change/proposal.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/check.go`
- `internal/cli/cli_test.go`
- `internal/cli/done.go`
- `internal/config/config.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/templates/files/proposal.md`
- `internal/templates/templates.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 2.1s, test 9.6s, docs 0s
- Rounds used: 1 of 2; verify failures: 0
