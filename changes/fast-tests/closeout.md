# Close-out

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
- **A long-lived `git cat-file --batch-check` per `Repo`:** Keeps real git and avoids repeated lookups, but `Repo` has no
  lifetime to close the child against, so idle processes would pile up across a test binary and a long run. The file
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
  just under 1 s that drive the same flow. Print-only, preview-only, resume-validation, and body-rendering tests stay
  in the short tier even when their setup builds a run.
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
