---
slug: fast-tests
status: implementing
created: "2026-12-03"
summary: Cut the git processes a run starts, give `-short` a real fast tier, and remove the tests' network calls and fixed sleeps, so the suite and the per-round gate run in a fraction of today's time.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-04T01:14:51Z"
area: orchestration
complexity: high
risk: high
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
