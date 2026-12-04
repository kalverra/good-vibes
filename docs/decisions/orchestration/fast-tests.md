---
id: adr-fast-tests
title: Make the test suite fast
type: decision
summary: Cut the git processes a run starts, give `-short` a real fast tier, and remove the tests' network calls and fixed sleeps, so the suite and the per-round gate run in a fraction of today's time.
area: orchestration
touched:
    - GLOSSARY.md
    - good-vibes.toml
    - internal/cli
    - internal/gate
    - internal/gitx
    - internal/implement
    - internal/orchestrate
    - internal/testkit
related:
    - commands
    - glossary
    - implement-sessions
    - orchestrated-runs
    - run-state
closed: "2026-12-04"
---

# Make the test suite fast

## Context

`go test ./...` takes about 100 seconds and burns about 580 CPU-seconds, most of it kernel time. The per-round gate runs
`go test -short ./...`, but only one test honors `-short`, so every gate round, pre-push hook, and CI job pays the full
cost. The final gate pays it again under `-race`.

The cost is git processes, not Go code. Measured on one machine, inside a sandbox that likely inflates spawn cost:

| Measure | Result |
| --- | --- |
| Git processes started by `orchestrate` tests | 27,519 (`cli` 3,712, `gitx` 1,262, `gate` 442) |
| One git process, even `git --version` | 6 to 7 ms |
| `orchestrate` alone | 50 s; 98 s inside the full suite |
| `-parallel` 4, 8, 14, 28 on `orchestrate` | 81 s, 52 s, 50 s, 54 s |
| `go test -race ./...` | 106 s, about the same as the plain run |
| Build and vet after an edit | 1.5 s |

More parallelism does not help, and `-race` costs no extra wall time: the machine is limited by how fast it can start
processes. Nearly all orchestrate test time (97%) sits in the 225 tests that drive a whole run, and a whole run starts
80 to 300 git processes. Test setup accounts for only 3 of them.

Tracing each call to its Go caller shows that the run itself repeats work:

```mermaid
flowchart LR
  subgraph today[One task today]
    T1[worker turn guard: stage + write tree, never read] --> T3[checkpoint: stage + write tree + commit + ref]
    T3 --> T4[forecast: rev-parse base tip]
    S1[setup: 7-8 separate rev-parse and worktree queries]
    G1[gate: status before and after readers, even with no reader]
  end
```

A worker turn stages and writes a tree that nothing reads, and the gate snapshots the worktree even when no reading
check runs. Ref lookups alone (`rev-parse --verify` for HEAD, the base tip, and run refs) are 4,087 calls, about 15% of
the total. Real runs pay this too: every extra process adds wall time to a user's run.

Three smaller costs add on top:

- A `models` command test leaves discovery unstubbed. It runs the real `agy` and `opencode` binaries, which call
  Google's servers. The test is slow and flaky off-line, and it depends on what the developer has installed.
- Two pre-check tests sleep past a hard-coded 2-second "slow pre-check" threshold.
- Several families of tests repeat a whole run to assert one detail, such as the four "resumes with a max-rounds
  override" variants and many parallel-group variants.

## Goals and non-goals

The gate runs on every worker round, so suite time multiplies across every run this repo makes on itself. Faster tests
mean shorter runs, faster pre-push, and cheaper CI.

Goals:

- Fewer git processes per run, in production code, so tests and real runs both get faster. Aim for a quarter fewer per
  run, and pin the count with a run-level budget test so it cannot creep back.
- A `-short` tier that skips whole-run tests and keeps every unit and package-level test. The per-round gate and
  pre-push use it, and a scoped gate check still runs whole-run tests when a task touches run-loop packages. The final
  gate and CI keep the full suite.
- No test reaches the network or runs an agent binary installed on the developer's machine.
- No test sleeps against a fixed production threshold.
- Merge whole-run tests that duplicate each other, where one run can carry every assertion without losing a case.

Success is a full `go test ./...` at least a third faster, a `go test -short ./...` at least three times faster than
today's full run, and no test removed without its assertions moving somewhere that still runs.

Non-goals:

- Replacing the git CLI with an in-process git library. It would remove spawn cost entirely but rewrite the whole git
  layer and its guarantees.
- Tuning `-p`, `-parallel`, or vet. Measured: they do not move wall time.
- Changing which git binary developers install. Apple's git starts about 18% faster than Homebrew's, but that is a
  machine choice, not a repo change.
- Changing what the final gate or CI runs.

## Decision

Cut repeated git work at its source in the run loop, split the suite into a short tier and a full tier, and make the
remaining tests hermetic and sleep-free.

```mermaid
flowchart LR
  subgraph before[Before]
    direction TB
    B2[worker turn guard tree] --> B4[checkpoint]
    B1[ref lookups: one git process each]
    B8[gate: status pair always]
    B5[gate round: full suite]
    B6[models test: real agy and opencode]
    B7[pre-check tests: sleep 2 s]
  end
  subgraph after[After]
    direction TB
    A2[worker turn guard: no tree]:::changed --> A4[checkpoint]
    A1[ref lookups: read ref files, git fallback]:::changed
    A10[gate: status pair only with readers]:::changed
    A11[scoped whole-run check]:::added
    A9[run-level git budget test]:::added
    A5[gate round: short tier]:::changed
    A8[final gate and CI: full suite]
    A6[models test: stubbed discovery]:::changed
    A7[pre-check tests: injected threshold]:::changed
  end
  classDef changed fill:#fde68a,stroke:#b45309
  classDef added fill:#bbf7d0,stroke:#15803d
```

The run loop stops asking git questions whose answers nobody reads. `gitx` answers plain ref lookups by reading the ref
files and falls back to git for any other layout. This narrows `adr-fast-test-suites`' rule of always shelling out to
git, for one read-only question.

Whole-run tests skip under `-short`. Unit and package-level tests still run, including the `gitx` tests, which cover
every git operation the run uses. A scoped `test-runs` gate check runs the whole-run tests whenever a task touches
run-loop packages. This answers `adr-fast-test-suites`' reason for rejecting a `-short` tier. The full suite still runs
before anything lands.

This beats the alternatives. Lowering parallelism or switching git binaries does not touch the cause. An in-process git
library would, but it is a far larger rewrite with new failure modes. Skipping tests alone would speed up the gate but
leave real runs slow and the full suite unchanged. Cutting calls at the source helps every caller, and the budget test
keeps the gain.

`complexity` is high because the turn guard's may-touch contract and git's ref storage rules (loose and packed refs,
symrefs, linked worktrees) must both hold exactly. `risk` is high because `Head` and `RefHash` feed worktree creation,
the turn guard, landing, and sync, so a wrong hash corrupts run state. The existing whole-run tests cover these paths
closely, and the new budget test catches regressions in the call count.

No high-level doc needs an amendment: module responsibilities and invariants stay the same, and no glossary term
changes.

## Overview

The suite's wall time is mostly git process spawns, so this change removed calls at their source and gave the suite a
short tier that still runs whole-run tests where they matter.

```mermaid
flowchart LR
  subgraph before[Before]
    direction TB
    B1[worker turn: stage + write an unread tree]
    B2[gate: status pair on every round]
    B3[every ref lookup: one git process]
    B4[task gate: full suite, ~100 s]
    B5[change copy: one hash-object per file]
    B6[cli tests: real agy and opencode]
    B7[slow-check tests: sleep past 2 s]
  end
  subgraph after[After]
    direction TB
    A1[worker turn: read head + design only]:::changed
    A2[gate: status pair only when a reader runs]:::changed
    A3[refs: loose and packed files, git fallback]:::changed
    A4[run budget: 65 git processes, pinned]:::added
    A5[task gate: go test -short, ~13 s]:::changed
    A6[test-runs: whole-run tests on run-loop changes]:::added
    A7[one hash-object call per change copy]:::changed
    A8[fake discovery + injected clock]:::changed
  end
  B1 --> A1
  B2 --> A2
  B3 --> A3
  B4 --> A5
  B5 --> A7
  B6 --> A8
  B7 --> A8
  A4 --> A5
  A6 --> A5
  classDef changed fill:#fde68a,stroke:#b45309
  classDef added fill:#bbf7d0,stroke:#15803d
```

Measured against the proposal's baseline: the full suite fell from 100 s to 48.67 s, the `-short` tier runs in 13.0 s,
and `internal/orchestrate` git processes fell from 27,519 to 20,911. No test was removed without its assertions moving.

## Consequences

- **Easier:** A task gate round now runs `go test -short ./...` in about 13 s instead of the full suite, and the full
  suite is less than half its old cost. Every change that touches run-loop code gets whole-run tests back through the
  scoped `test-runs` check, so the speedup does not hide run-loop regressions until the final gate.
- **Easier:** Real runs get faster too, not just tests. A warm `Repo` answers `HEAD` and `refs/...` lookups with no git
  process, and a worker turn no longer stages and trees a worktree nobody reads.
- **Easier:** The suite is hermetic and sleep-free. No cli test starts `agy` or `opencode`, and the two slow-pre-check
  tests advance a fake clock instead of sleeping.
- **Harder:** A change matching the `test-runs` paths pays about a minute for the whole-run tests on top of the short
  suite. Adding a whole-run test in a new package now fails the guard until its package is in both the check's `run` and
  `paths`, which is deliberate friction.
- **Harder:** `gitx` now holds a second, narrow implementation of git's ref storage. It answers only the plain files
  layout and hands everything else to git, so maintainers must keep the fallback list current as git adds backends.
  `RefHash` also no longer asks git whether the named object exists, so a ref pointing at a pruned object reads as
  present.
- **Harder:** The run-level budget pins an exact process count that can move on a git upgrade that spawns different
  helpers. The guard that ties `WholeRun` callers to `test-runs` is a literal source scan, so an alias or wrapper can
  evade it.
- **Revisit:** Whole-run coverage outside the `test-runs` paths is only checked at the final gate. If a whole-run
  regression first shows up there, widen `paths` rather than adding round-level cost everywhere.
- **Revisit:** 48.67 s is short of the earlier `adr-fast-test-suites` sub-15s orchestrate stretch target. The remaining
  slow families and the largest remaining git callers are the place to look next.
- **Revisit:** `test-runs` reruns packages the `test` check already covers with `-short`, relying on Go's shared test
  cache to keep the overlap cheap. A future tier split may make that separation cleaner.

## Alternatives considered

- **In-process git library (such as go-git):** Would remove spawn cost entirely but rewrite the whole git layer and lose
  the guarantee that behavior matches the user's real git. Rejected in the proposal and the earlier `fast-test-suites`
  ADR.
- **A long-lived `git cat-file --batch-check` per `Repo`:** Keeps real git and avoids repeated lookups, but `Repo` has
  no lifetime to close the child against, so idle processes would pile up across a test binary and a long run. The file
  reader with a git fallback avoids both.
- **Caching the forecast tip:** A person can move the base branch at any time, so the cache would need invalidation that
  costs the same lookup it saves.
- **Reusing a staged tree between `changedSince` and a review's `DiffSince`:** Fixing checks and readers may write, and
  proving they did not costs the same `git status` the reuse would save.
- **Skipping whole-run tests under `-short` with no scoped check:** The earlier ADR rejected this because agents would
  skip the tests most likely to break. The `test-runs` check answers that objection while keeping the short tier.
- **Raising `-parallel` or switching git binaries:** Measurements showed flat or worse times and no change to the
  spawn-bound cause.
- **Building a shared fixture repo once per package:** Prior work found setup is only about 3 of the 80 to 300 git calls
  a whole-run test makes, so the cost was in production code the tests drive, not fixture setup.
- **Merging every similar whole-run test:** Families such as `*ResumesWithMaxRoundsOverride` and `TestImplement*` differ
  in a config value, an injected failure, or a resume point, so each remains its own run under the design's merge rule.

## Implementation notes

- **The plan was wrong about the checkpoint stage.** The proposal counted "three back-to-back stages"; the design
  corrected this and the code follows it. Only the worker turn's pre-turn tree was unread, because the binary ticks the
  design between a reviewer batch and the task checkpoint, so the checkpoint's stage is still needed.
- **The ref reader falls back broadly.** It declines on reftable, per-worktree refs, revision expressions, malformed ref
  names or contents, unreadable files, symref depth over 5, and a missing `HEAD`. `CurrentBranch` on an unborn `HEAD`
  still returns git's error rather than the branch name, and a missing `HEAD` returns a wrapped `ErrNoCommits`; callers
  only check error presence.
- **One memo serves both git dirs.** `Repo` memoizes `rev-parse --git-dir --git-common-dir` as `gitDirs`, replacing the
  old `commonDir` memo, so a repo pays one call and `CommonDir` and the reader share it.
- **The run budget measures only the run loop.** The counting `git` shim goes on `PATH` after the project fixture is
  built, so fixture `init`/`add`/`commit` calls stay out of the pinned 65. `TestRunGitBudget` is itself a whole-run test
  and skips under `-short`.
- **The cli skip list is a judgement.** Tests over 1 s that drive a whole flow are marked, plus two PR refusal tests
  just under 1 s that drive the same flow. Print-only, preview-only, resume-validation, and body-rendering tests stay in
  the short tier even when their setup builds a run.
- **The guard checks files, not just packages.** It requires the calling package to appear in `run` and the calling
  `_test.go` file to match `paths`, slightly stronger than the design's package-level wording. `internal/testkit` is
  treated as the marker package and skipped.
- **`test-runs` has a placeholder `quick`.** It copies the existing `test` check's `go test ./path/to/pkg/` because the
  design did not specify one.

## Follow-ups

- **Re-examine the `test-runs` path set after a whole-run regression escapes to the final gate.** Propose widening
  `paths`, or add a narrower check, rather than accepting a late failure.
- **Replace the literal `testkit.WholeRun(` scan with an AST check** so an alias or helper wrapper cannot hide a
  whole-run test from the guard.
- **Add `internal/testkit` to the `test-runs` paths** if a change to `WholeRun` alone should rerun the whole-run suite;
  today it does not.
- **Break up or isolate the next slowest whole-run families** (the remaining `TestRunParallelGroup*`, stop-condition
  pairs, and PR branch-state variants) to continue toward the earlier sub-15s orchestrate target.
- **Revisit `TestPRPublishesDoneRun`** if publishing ever skips already-merged branches; both merged subtests assume the
  squash warning still appears.
- **Refresh the run-level budget when the installed git changes its internal spawning**, and document the new count in
  the same change that changes it.

## Docs checked

- docs/concepts/implement-sessions.md — still true: the pre-check section describes order, timeouts, and failure
  handling; the injectable clock changes no behavior it states. (claude@claude-opus-5-5)
- docs/concepts/orchestrated-runs.md — still true: it describes the gate's fixing and reading checks and the may-touch
  policy, not the internal `git status` snapshots, the worker turn's tree, or how `gitx` resolves refs.
  (claude@claude-opus-5-5)
- docs/reference/commands.md — still true: the cli diff touches only tests (whole-run markers, merged `pr` tests, a fake
  discovery catalog); no command, flag, or output changed. (claude@claude-opus-5-5)
- docs/reference/run-state.md — still true: the run record, blocker fields, and read model are unchanged.
  `turnResult.before` and the change-copy hashes keep their saved shape. (claude@claude-opus-5-5)
