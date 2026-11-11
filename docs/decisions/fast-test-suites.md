---
id: adr-fast-test-suites
title: Make the orchestrate and herdr test suites fast
type: decision
summary: '```mermaid flowchart LR subgraph Before T1[each orchestrate test] --> G1[init a repo with many git calls] H1[herdr package tests] --> A1[real herdr-app check, every run] end subgraph After T2[each orchestrate test] --> C2[copy a fixture repo built once]:::new H2[herdr package tests] --> S2[fast tests by default]:::new V2[verify check for mod files]:::new --> A2[real herdr-app check] end classDef new fill:#d4f4dd,stroke:#2a7 ``` Build the orchestrate test repository once per package run and copy it for each test, then cut the `git` calls each test makes.'
last_verified: "2026-11-11"
---

# Make the orchestrate and herdr test suites fast

## Context

Two packages set the pace of every test run in this repo. In run `20261111-190140-usage-breakdown` (58 minutes, five
small tasks), agents and gates spent 27 minutes in `go test`, and most of that was these two packages:

- **orchestrate** takes 50–99s. 146 of its tests take over 2s each, 1,220s in total. One of them takes 4.2s alone at 6%
  CPU and 14s in a parallel run. The time goes to waiting on child processes, mostly `git`, as each test builds and
  drives a real repository.
- **herdr** takes 1–90s. Its mod check test runs the real `herdr-app check`, which opens a hidden window. That call took
  between 0.8s and 45s in the same run, depending on load.

Every change that touches the run loop or the panel touches one of these packages, so an agent's "quick" check on what
it touched is never quick. Phase 3 of that run spent 288s in `go test ./internal/herdr/...` and 289s in
`herdr-app check`.

## Goals and non-goals

**Why now:** good-vibes builds itself with its own flow. Slow tests in these two packages make every run on this repo
slower and hide the flow's own overhead.

**Success looks like:**

- The orchestrate package runs in under 15s on a quiet machine, with the same coverage.
- The herdr package runs in a few seconds without `herdr-app`, and the real mod check still runs whenever the mod
  changes.
- No test loses coverage of the behavior it checks.

**Non-goals:**

- Making the flow skip or cache checks. That is `reuse-check-results`, and it works for every repo.
- Speeding up other packages, which are already fast.
- Changing how `herdr-app check` works.

## Decision

```mermaid
flowchart LR
  subgraph Before
    T1[each orchestrate test] --> G1[init a repo with many git calls]
    H1[herdr package tests] --> A1[real herdr-app check, every run]
  end
  subgraph After
    T2[each orchestrate test] --> C2[copy a fixture repo built once]:::new
    H2[herdr package tests] --> S2[fast tests by default]:::new
    V2[verify check for mod files]:::new --> A2[real herdr-app check]
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

Build the orchestrate test repository once per package run and copy it for each test, then cut the `git` calls each test
makes. Profile first: if a few helpers make most of the calls, fix those helpers before touching tests. Move the real
`herdr-app check` test out of the default `go test` run and into a verify check whose paths match only the mod files, so
it runs exactly when the mod changes.

This beats raising parallelism or splitting packages, because both keep the per-test `git` cost and only spread it
across cores another run may be using. Effort is medium: the work is profiling and helper surgery across many tests,
with care to keep each test's behavior, but no new design.

## Consequences

Test runs are significantly faster across the two slowest packages:

- `internal/herdr` test runs dropped from 1–90s down to 0.13–0.29s in standard `go test ./...` runs. The slow GUI
  checker runs only via the `mod` verify check when mod files or `install.go` change.
- `internal/orchestrate` dropped from 50–99s (under load) and 27–30s (quiet) to 21–23s, cutting over 3,400 git process
  spawns per package run (from 15,923 to 12,511).
- Steady-state `StageAll` takes 1 git call (`add -A`) in standard projects where `.good-vibes` is ignored and untracked,
  while safely retaining the reset in unignored or tracked configurations.
- `Snapshot` saves 2 calls per invocation (direct `commit-tree -p HEAD` and memoized root/prefix), and `Worktree` reuses
  its local `*Repo` across all operations (`Snapshot`, `Tree`, `DiffSince`, `Head`, `Replay`).
- Process budgets pinned in `internal/gitx/budget_test.go` safeguard against accidental process spawn creep.
- Test suites in `orchestrate`, `gitx`, and `cli` are hermetic: they ignore user global and system git config, and use
  fixed test identities.

What got harder: tests initializing git repositories that expect branch `main` must pass `-b main` because
`init.defaultBranch` from user configuration is hidden. Running the embedded mod check in development now requires
setting `GOOD_VIBES_HERDR_CHECK=1` or running `good-vibes gate` with changed mod files.

What we would revisit: the remaining hot call patterns in `orchestrate` to reach the original 15s stretch target.

## Alternatives considered

- **Shared fixture repo built once and copied per test:** Rejected because fixture setup (`git init` plus initial
  commit) accounts for only ~3 out of ~57 calls per test (~5%). The spawn overhead was in production code driven by the
  tests, not in `init`.
- **Raising `-parallel` (to 32 or 64):** Rejected after measurement showed flat or worse times (30.4s to 34.5s) due to
  kernel fork/exec saturation on macOS.
- **In-process git library (such as go-git):** Rejected to preserve `gitx`'s core design principle of shelling out to
  real git so behavior matches the user's environment exactly.
- **A `-short` tier skipping run scenarios:** Rejected because agents running quick checks would skip the tests most
  likely to break, leaving failures to the gate.
- **Unconditional `git add -A -- . ':(exclude).good-vibes'`:** Rejected because git exits 1 when an exclude pathspec
  matches a pattern in `.gitignore`. Exclude is only passed when the folder is neither ignored nor tracked.

## Implementation notes

- **Target shortfall:** The 15s stretch target was not reached (achieved 22.3–23.7s). The hermetic environment variables
  in `TestMain` did not yield the 1–2ms per call cut indicated by microbenchmarks because kernel process spawn overhead
  dominates.
- **Fixture `.gitignore` dependency:** The 1-call `StageAll` saving requires `.good-vibes/` to be ignored. Without this
  entry in test fixtures or project root, `StageAll` must defensively keep `git reset` (totaling ~14,800 calls). Test
  fixtures now write `.gitignore` to match `good-vibes init`.
- **Probe and memo lifetime:** `Repo` memoizes facts (`IsRepo`, `Root`, `commonDir`, `prefix`) and `runDirProbe` for the
  lifetime of the `Repo` instance. Worktrees and runs hold stable roots, so in-memory cache invalidation is unnecessary
  during run lifecycles.
- **`Snapshot` on unborn HEAD:** Passing `-p HEAD` to `commit-tree` directly causes `Snapshot` to fail with git's error
  if called on a repository with no commits. `EnsureWorktree` prevents runs in uncommitted repositories beforehand.
- **Mod check in CI:** `TestCheckEmbeddedMod` continues to skip when `herdr-app` is missing from `PATH`.

## Follow-ups

- **Cut remaining hot git call patterns in `orchestrate`:** Target the 1,122 `status --porcelain` and 916
  `diff --cached --name-only` calls, followed by 1,623 `write-tree` and 1,015 `rev-parse --verify HEAD` calls to reach
  sub-15s package execution time.
