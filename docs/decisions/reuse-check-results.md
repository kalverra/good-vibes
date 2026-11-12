---
id: adr-reuse-check-results
title: Reuse check results the tree already earned
type: decision
summary: '```mermaid flowchart LR subgraph Before W1[worker runs raw command] --> X1[result lost] G1[gate] --> R1[runs every matching check] end subgraph After W2[worker runs check via binary]:::new --> L2[(results keyed by command + input digests)]:::new G2[gate] --> Q2{same key passed?}:::new Q2 -- yes --> U2[reuse, marked reused]:::new Q2 -- no --> R2[run the check] R2 --> L2 end classDef new fill:#d4f4dd,stroke:#2a7 ``` First, the binary runs every check, whether a gate or an agent asked for it, in one fixed environment per run: the same working directory, temp directory, and tool cache settings.'
last_verified: "2026-11-11"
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
  test opens, and by the environment variables it reads. The gate and the worker share one worktree, so the cache should
  hit. It does not, because the agent's shell and the gate run with different environments. Phase 1's handoff ran
  `go test ./...` on the exact tree the gate had just passed, before any edit, and it took 68s instead of about 1s. This
  repo's tests read `PATH` and `TMPDIR`, and changing `TMPDIR` alone makes every package miss. Sandboxed harnesses
  commonly rewrite `TMPDIR`, so this is not specific to one harness.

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

First, the binary runs every check, whether a gate or an agent asked for it, in one fixed environment per run: the same
working directory, temp directory, and tool cache settings. That alone lets each tool's own cache work as designed. For
Go it is the bigger win, because `go test` reruns only the packages an edit affects, while a key over every `.go` file
misses on any edit.

Second, the binary records each check's result under a key built from the check's command, that environment, and a
digest of every file its `paths` match. This catches exact repeats for tools with no cache of their own, and skips even
a cached tool's startup. Agents get a binary command that runs a named configured check, or its quick form, and records
the result the same way. Before running a check, the gate looks up the key. A pass on identical inputs is reused and
shown as reused. A failure is never reused, so a flaky failure always gets a fresh run. Fix commands get the same
treatment and run only when a file they apply to changed. Worker and handoff prompts point agents at the command and say
that a reused pass is the real thing.

This beats tightening prompt wording alone. Earlier changes already told workers not to run the full suite, and the logs
show they still do, because they want proof the tree is green. Giving them a cheap way to get that proof works with that
instinct. It also beats skipping the gate after a worker's own run, because only the binary can confirm the command and
the inputs match. A check with no `paths` reads the whole tree, so its key covers the whole tree and it is reused only
when nothing at all changed. Effort is medium: the keying rule must be exactly right, or a stale pass hides a broken
tree, and the change touches the gate, a new agent command, prompts, and every view of the check line.

## Consequences

Checks now run in one fixed environment per run, and a pass is stored under a key built from its name, command, pinned
environment values, and a digest of every file its `paths` match. The gate reuses that pass when the key matches, and so
does a later agent run. Fix commands are skipped when the whole tree is unchanged since the last fix.

What got easier:

- A worker's `good-vibes verify test` and the gate's own run share one environment and one store, so the gate shows
  `test ✓ reused` instead of repeating the suite. Go's own cache also hits across the two, so unchanged packages report
  `(cached)`.
- Handoffs and other doc-only turns cost no test time when no code changed.
- Every reuse names its source in the check line, verify log, reviewer summary, `status --json`, the TUI, and the panel.
- The final gate still runs fresh, so approval never rests on a reused pass.

What got harder:

- A check's `paths` now decide correctness of reuse as well as whether the check runs. A check that reads a file outside
  its `paths` can reuse a stale pass; the final gate and the reuse line are the only alarms.
- The input digest runs `git ls-files -s` and `git status` once per check, per gate. That is cheap at this repo's size
  but is the first place to look if gate timing regresses.
- A resume on another host misses every record, because `PATH` and the temp variables are part of the key. That is
  correct, but it means cross-machine resume gets no reuse.
- A fix command that failed without changing the tree leaves a tree digest that makes the next gate skip the fix. Fix
  status is logged rather than gated, so the cost is a missed retry; the checks still run.

What we would revisit: computing the input digest once per gate and filtering it per check, and a way to drop an
inherited pin in the final gate.

## Alternatives considered

- **Trust the worker's raw command runs.** The binary cannot see the command, the environment, or the tree the worker
  ran on, so it cannot tell a real pass from a lucky one.
- **Skip the gate when the worker already ran the checks.** Same blindness, plus a worker that lies or misreads output
  would pass unbelted.
- **Rely only on each tool's own cache.** Fixing the environment does most of the work for Go, but tools with no cache
  repeat every time and even a cached run pays startup and linking. The environment mismatch also blocked the cache this
  was supposed to unlock.
- **Tighten the prompt alone.** Earlier changes already told workers not to run the full suite, and the logs still show
  full runs, because workers want proof the tree is green. The binary had to offer a cheap way to get that proof.
- **Pin the whole environment.** It breaks tools that read `HOME`, credentials, or sockets that differ inside a sandbox.
  Only variables known to move cache keys are pinned.
- **Key Go checks on every `.go` file.** That misses on any edit, while `go test` itself reruns only the affected
  packages. The per-check input digest plus the tool cache covers both cases.

## Implementation notes

- The design's `Options` sketch had no field for the env values that move the key. `KeyEnv` was added so the key hashes
  only the pinned part of the command environment, never inherited values such as `HOME`. Hashing the full environment
  would miss whenever another shell started the gate.
- `[implement.verify] env` is baked into the saved profile when it is first built, not reapplied on each gate.
  `[implement.final.verify] env` still layers over the saved profile. Editing `implement.verify.env` mid-run therefore
  does not change a resumed run's environment; a fresh run picks it up. There is no way to unpin an inherited variable
  for the final gate except setting the same key to an empty value.
- The temp folder sits inside the worktree so any sandbox that lets an agent edit code also lets a check write temp
  files. That folder is under the repository, so the profile extends `GIT_CEILING_DIRECTORIES` to stop git discovery
  there. Without the ceiling this repo's own suite failed, because `t.TempDir()` discovered the outer repository and a
  test worktree left a branch checked out.
- A reused pass settles straight from queued to passed, with the original duration and no `running` state, because there
  is no command to watch.
- If the input digest cannot be computed (for example, git is unavailable), reuse is turned off for that check without a
  warning. The check runs normally; only the opportunity to reuse is lost.
- `verify --exec` with one argument runs through `sh -c`, so a quoted pipeline works. With several arguments it keeps
  their boundaries and runs a plain command, so shell operators are not interpreted.
- An agent record's label uses the saved cursor. During the handoff step the cursor is already past the last task, so a
  run can record `agent p3 t3` in a phase with two tasks. The label is provenance only; the key and the reuse decision
  do not depend on it.
- A failed profile build is fatal during run setup but only warns inside a gate, which keeps the lane's existing
  profile. That matches the sandbox-refuses-the-temp-folder risk: the failure shows up as a command error.

## Follow-ups

- **Key the fix skip on fix exit status:** record the fix digest only when every fix command exits zero, so a transient
  fix failure runs again on the next gate instead of being skipped.
- **Compute the input digest once per gate:** build it at gate start and filter it per check if the per-check `ls-files`
  and `status` calls show up in gate timing.
- **Allow removing an inherited env pin for the final gate:** add an explicit way to unset a profile variable, rather
  than requiring an empty value.
- **Watch worker transcripts for raw `go test`:** tighten the prompt further if workers keep bypassing
  `good-vibes verify` after this change.
- **Check how loose `paths` behaves in a real project:** a project whose checks read files outside their `paths` is the
  main stale-pass risk. A short guide on declaring `paths` well would help before other repos adopt the flow.
