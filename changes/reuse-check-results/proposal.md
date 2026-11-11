---
slug: reuse-check-results
status: implementing
created: "2026-11-11"
effort: medium
---

# Reuse check results the tree already earned

## Context

A check's result depends on its command and the files it reads. Today nothing records that. Each party that wants a
green tree runs the checks again, even when nothing they read has changed.

In run `20261111-190140-usage-breakdown` (58 minutes), the run spent about 34 minutes in tests and checks. Much of it
repeated work:

- **Workers run the full suite, then the gate runs it again.** The prompt says the binary runs the full list once.
  Workers still ran full `go test ./...` 7 times and package tests 30 times, often right before the gate ran the same
  commands on the same tree.
- **Handoffs repeat the gate.** Each phase handoff starts after the gate passed. The handoff prompt says "Leave the
  worktree green", so all four handoffs re-ran the suite. The handoffs took 14.5 minutes, and about 10 of those were
  tool time, mostly tests. Phase 1's handoff ran the full suite twice.
- **Fix commands run every time.** The gate runs `golangci-lint run ./... --fix` before every check, even when no file
  it could touch has changed.
- **Tools' own caches miss between the agent and the gate.** `go test` caches results by test binary, by the files a
  test opens, and by the environment variables it reads. The gate and the worker share one worktree, so the cache
  should hit. It does not, because the agent's shell and the gate run with different environments. Phase 1's handoff
  ran `go test ./...` on the exact tree the gate had just passed, before any edit, and it took 68s instead of about
  1s. This repo's tests read `PATH` and `TMPDIR`, and changing `TMPDIR` alone makes every package miss. Sandboxed
  harnesses commonly rewrite `TMPDIR`, so this is not specific to one harness.

```mermaid
sequenceDiagram
  participant W as Worker
  participant G as Gate
  participant H as Handoff
  W->>W: go test ./... (tree T)
  W-->>G: turn ends
  G->>G: fix, then go test ./... (tree T again)
  G-->>H: phase ends
  H->>H: go test ./... (tree T + one doc)
```

## Goals and non-goals

**Why now:** this waste hits every repo that uses the flow, and it grows with the cost of the suite. A slow suite pays
for itself two or three times per task.

**Success looks like:**

- A check that passed on the exact inputs it reads is not run again by the gate or by an agent.
- An agent that runs a configured check through the binary gets the same command, output, and result the gate would
  give, and the gate can reuse that pass.
- Handoff and other doc-only turns cost no test time when no code changed.
- Every reused result says so in the check line, the verify log, and the reviewer summary, with where it came from.

**Non-goals:**

- Caching inside a check, such as test-level caching. Tools like `go test` already do that.
- Reusing results across machines or in CI.
- Reusing results in the final gate. It stays a fresh run of its own checks.
- Controlling raw commands an agent runs on its own. Those stay allowed; they just cannot be reused.

## Decision

```mermaid
flowchart LR
  subgraph Before
    W1[worker runs raw command] --> X1[result lost]
    G1[gate] --> R1[runs every matching check]
  end
  subgraph After
    W2[worker runs check via binary]:::new --> L2[(results keyed by command + input digests)]:::new
    G2[gate] --> Q2{same key passed?}:::new
    Q2 -- yes --> U2[reuse, marked reused]:::new
    Q2 -- no --> R2[run the check]
    R2 --> L2
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

First, the binary runs every check, whether a gate or an agent asked for it, in one fixed environment per run: the
same working directory, temp directory, and tool cache settings. That alone lets each tool's own cache work as
designed. For Go it is the bigger win, because `go test` reruns only the packages an edit affects, while a key over
every `.go` file misses on any edit.

Second, the binary records each check's result under a key built from the check's command, that environment, and a
digest of every file its `paths` match. This catches exact repeats for tools with no cache of their own, and skips
even a cached tool's startup. Agents get a binary command that runs a named configured check, or its quick form, and records the
result the same way. Before running a check, the gate looks up the key. A pass on identical inputs is reused and shown
as reused. A failure is never reused, so a flaky failure always gets a fresh run. Fix commands get the same treatment
and run only when a file they apply to changed. Worker and handoff prompts point agents at the command and say that a
reused pass is the real thing.

This beats tightening prompt wording alone. Earlier changes already told workers not to run the full suite, and the
logs show they still do, because they want proof the tree is green. Giving them a cheap way to get that proof works
with that instinct. It also beats skipping the gate after a worker's own run, because only the binary can confirm the
command and the inputs match. A check with no `paths` reads the whole tree, so its key covers the whole tree and it is
reused only when nothing at all changed. Effort is medium: the keying rule must be exactly right, or a stale pass hides
a broken tree, and the change touches the gate, a new agent command, prompts, and every view of the check line.
