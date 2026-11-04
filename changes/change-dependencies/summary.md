---
slug: change-dependencies
run: 20261104-164843-change-dependencies
outcome: done
generated: 2026-11-04T17:11:12Z
---

# Run summary: change-dependencies

## Outcome

- Status: done
- Branch: change-dependencies
- Final verdict: no final review

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 5
- Duration: 15m52s
- Cost: $—
- Input tokens: 0
- Output tokens: 0
- Cache read tokens: 0

## Phases

### Phase 1: Resolve and check dependencies

Tasks:

- [x] Add `Meta.DependsOn`, `Config.DecisionsDir` (and switch `done.go` to it), and `internal/change/depends.go` with
      `Dependencies`, `Resolve`, `Unmet`, and `Problems`, with table tests for every case in Verification. Wire
      `Problems` into `check.Change`, `check.All`, and `good-vibes check <slug>` as `depends` findings, with CLI tests
      for a missing slug and a cycle. Document `depends_on` in the proposal front matter list in
      `docs/concepts/change-lifecycle.md` and the `depends` rule in `docs/reference/commands.md`.
- [x] Add `--depends-on` to `good-vibes propose`, writing the list into the scaffolded front matter, with a CLI test.
      Update the `propose` entry in `docs/reference/commands.md`.

Phase totals: 2 checkpoints, 5m50s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

- `change.Meta` now has `DependsOn []string` with `yaml:"depends_on,omitempty"`, so strict front matter parsing accepts
  the key.
- `Config.DecisionsDir(projectDir)` returns the ADR folder and whether a `decision` doc type exists. `done.go` uses it
  instead of duplicating the docs type lookup and path join.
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
- `good-vibes propose` accepts `--depends-on a,b`, trims and validates the slugs, and writes `depends_on: [a, b]` into
  the scaffolded front matter. The key is omitted when the list is empty.
- `docs/concepts/change-lifecycle.md` documents the proposal front matter and `depends_on`. `docs/reference/commands.md`
  documents `propose --depends-on` and the `depends` check rule.
- Tests cover resolution for every active status, ADR-closed dependencies, missing slugs, stale ADR plus active folder,
  no decision type, rejected dependencies, list order, `Unmet`, and every `Problems` case including two- and
  three-change cycles. CLI tests cover propose output, omitting the key, a missing dependency, and a cycle, including
  that `check b` reports only `b`'s problems.

### Phase 2: Stop implement on unmet dependencies

Tasks:

- [x] Add `implement.CheckDependencies` and call it from `good-vibes implement` before the start screen, resume picker,
      session path, or run, and from `orchestrate.Start` before the new-run and resume branches. Make `--print` print a
      `waits on:` line instead of stopping. Add the new-run, session, after-close, resume, `--print`, and direct `Start`
      tests from Verification. Describe the gate in `docs/concepts/change-lifecycle.md` and the `implement` entry in
      `docs/reference/commands.md`.
- [x] Show waiting changes in `good-vibes status`: the `(waiting)` suffix in the table and `depends on:` lines for one
      change, with CLI tests. Update the `status` entry in `docs/reference/commands.md`.
- [x] Docs: add `depends_on` to the propose and design guidance in `AGENTS.md` and `.agents/skills/propose`, so agents
      record the order between changes in front matter instead of prose. Run `good-vibes docs lint`.

Phase totals: 3 checkpoints, 10m2s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

- Added `internal/implement/depends.go` with:
  - `UnmetDependencies`, which reads `depends_on` from the main tree at the project dir.
  - `CheckDependencies`, which names every unmet dependency and tells the reader how to fix or override the list.
  - `DependencyState`, which renders `designed`, `done`, or `not found` for a dependency.
- `good-vibes implement` now calls `CheckDependencies` after the `--print` branch and before a resume picker, the start
  screen, a session, or an orchestrated run. Both session and orchestrated styles stop at the gate.
- `--print` no longer stops. It prints one `waits on: <slug> (<state>)` line per unmet dependency, for both the session
  prompt and the orchestrated plan, then prints the rest and exits zero.
- `orchestrate.Start` calls the same gate before the new-run and resume branches, so library callers and resumes stop
  before a run record, claim, or worktree is created.
- `good-vibes status` shows `(waiting)` after the status for any change with an unmet dependency, next to `(run)`.
  `good-vibes status <slug>` prints one `depends on: <slug> (<state>)` line per dependency, in list order. Both read the
  main tree.
- Tests cover the new-run gate for both styles, stopping before the start screen, starting after `done` closes the
  dependency, resuming after a dependency closes on main only, `--print` in both styles, direct `orchestrate.Start` with
  no worktree created, the `(waiting)` suffix, and the `depends on:` lines before and after closing.
- Documented the gate, the `waits on:` behavior, and the main-tree rule in `docs/concepts/change-lifecycle.md` and
  `docs/reference/commands.md`.
- Added `depends_on` guidance to `AGENTS.md` and `.agents/skills/propose/SKILL.md` so agents record order in front
  matter rather than prose.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open blockers: none

## Open nits

None.
