---
slug: temp-outside-tree
status: implementing
created: "2026-11-15"
effort: easy
---

# Keep run temp files out of the module root

## Context

A run points `TMPDIR`, `TMP`, `TEMP`, and `GOTMPDIR` at a folder inside the worktree so every gate command and every
`good-vibes verify` call sees the same temp path. The reason, from the code: a pinned path lets a worker's command and
the gate share a tool cache entry.

For `go test`, that choice defeats the cache. Go re-checks every file a test opens under the module root before it
reuses a result. The worktree is the module root. A test that calls `t.TempDir()` creates files there, deletes them, and
so changes its own inputs. The next run sees a different input set and runs again.

The numbers, from 54 gate `go test ./...` logs across five recent runs:

| | Result |
|---|---|
| Packages that ever hit the cache | 3 of 23 (`frontmatter`, `markdown`, `ticket`) |
| `orchestrate`, `cli`, `runner`, `gitx`, `gate`, `harness`, and 14 more | 0 hits in 54 runs |
| `pricing`, `quality`, `discover`, `watch` (nothing changed in them) | 0 hits |

The same packages hit the cache on the second run when the temp folder sits outside the module root, and miss when it
sits inside. I reproduced both on this repo. The test binary, args, and inputs were identical.

```mermaid
flowchart LR
  GATE[gate or verify] -->|TMPDIR| IN[temp folder inside worktree]
  IN -->|t.TempDir files| ROOT[module root]
  ROOT -->|Go re-checks these files| MISS[cache miss every run]
```

`go test ./...` is the long pole of every gate: about 60s, almost all of it `internal/orchestrate`. The gate runs it
after every task and again for `race` after every final fix round.

## Goals and non-goals

**Why now:** the gate is the largest block of time a run spends that no model is involved in. Runs spend 11–19% of wall
time in gate verify. Part of that is avoidable work that Go would skip if we let it.

**Success looks like:**

- Two gate runs over an unchanged package use Go's cached result for it.
- A task that changes one package reruns that package and what depends on it, and nothing else.
- The final gate still runs every test fresh. Go trusts a cached pass for tests that read state outside the module root,
  such as a tool on `PATH` or a file in `HOME`. The final gate is the last word, so it must not take that trust.
- Nothing else about a check's environment changes: the same variables, pinned in the same order, with the same override
  rules.

**Non-goals:**

- Making an agent's own `go test` share a cache entry with the gate. The profile reaches gate checks and
  `good-vibes verify`, not the agent's shell. Giving it to every harness turn is a separate change with its own risk to
  each harness's temp use.
- Speeding up the tests. A cache hit removes work for packages the task did not touch; `orchestrate` still takes about
  60s whenever its inputs change.
- Other languages. This change is the Go rule. Other ecosystems may behave differently; none was measured.

I expect a partial gain, not a free one. A change in `config` still invalidates `orchestrate` and everything above it.
Replaying the diffs of the five runs against the package graph, `orchestrate` stays clean in 5 of 21 Go-changing task
gates. Summed package time saved is about 37%, but wall time saves less because `orchestrate` sets it. The cache also
helps `good-vibes verify` calls and repeat runs on an unchanged tree.

## Decision

Move the run temp folder out of the module root and keep everything else about the profile.

```mermaid
flowchart LR
  subgraph Before
    W1[worktree = module root] --- T1[.good-vibes/tmp inside it]
  end
  subgraph After
    W2[worktree = module root]
    T2[temp folder next to the worktree]
  end
```

The folder stays per worktree, so lanes keep separate temp space, and it still sits under the ignored `.good-vibes/`
folder, so it never reaches a checkpoint. It is created with the profile and removed with the worktree. A pinned `env`
entry still overrides any of the variables.

A cache hit trades a fresh run for Go's judgment that nothing changed. That judgment is sound for files in the module
and weaker for state outside it. Task gates accept the trade, since the final gate follows. The final gate pins
`-count=1` so it never does: this repo sets it in its config, and the docs tell Go projects to do the same.

Alternatives:

- **Tune Go's cache with a flag or env variable.** None exempts files under the module root.
- **Stop pinning temp variables.** The inherited `TMPDIR` can differ between a worker's process and the gate's, which
  breaks the key match the pin exists to protect, and tests would write into the shared system temp.
- **Keep the folder inside the worktree and make tests avoid temp files.** It fixes this repo only, and every Go project
  using good-vibes would carry the same cost.

`effort` is `easy`. The change is one path rule in one package, its callers, and two docs. The only subtle part is Go's
cache rule, which the design states and an end-to-end test pins.
