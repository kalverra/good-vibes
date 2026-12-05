---
slug: personal-checks
status: implementing
created: "2026-12-04"
summary: Let a person satisfy the checks gate from good-vibes.local.toml, so a repo that has not run init can still start a real orchestrated run.
accepted_by:
    - adam
accepted_at: "2026-12-04T21:59:16Z"
area: orchestration
complexity: medium
risk: medium
---

# Satisfy the checks gate without adopting the repo

## Context

An orchestrated run is refused when neither `implement.verify` nor `implement.final.verify` has a check. The guard is
right: a run with no checks reports a pass it never earned.

But a person trying good-vibes on a repo the team has not adopted hits a wall. In a repo with no `good-vibes.toml`,
`implement <slug> --style orchestrated --print` ends with:

```text
blocked: no project checks in implement.verify or implement.final.verify; run the gv-configure skill (good-vibes guide configure), or set implement.require_checks = false
```

Both ways out are bad for this person:

1. **`gv-configure` writes to the team's repo.** The skill edits the committed `good-vibes.toml` and forbids writing to
   any other layer. The fix adds a tracked file the team sees in review. The skill is also not installed without `init`;
   only `good-vibes guide configure` reaches it.
2. **`require_checks = false` drops the gate.** The run has no evidence at all.

So the person most likely to be unconvinced turns the gate off on their first run.

The private layer already exists. `config.Load` merges `good-vibes.local.toml` over the project config, and the gate
counts the merged result. Two things keep it from working today:

- **It is not private.** Only `init` adds `good-vibes.local.toml` to `.gitignore`. In an un-adopted repo it shows in
  `git status`.
- **Workers cannot run its checks.** The orchestrator loads config in the main checkout, so the gate sees local checks.
  But a worker runs `good-vibes verify <name>` inside the run worktree, which has no copy of the local file. The checks
  the prompt lists are missing there.

```mermaid
flowchart LR
  RUN[implement] --> GATE{any check?}
  GATE -->|no| REFUSE[refused]
  REFUSE --> A[gv-configure: edit committed good-vibes.toml]
  REFUSE --> B[require_checks = false]
  A -.->|tracked file| TEAM[teammates see it]
  B -.->|no evidence| LOW[unearned pass]
```

The repo almost always has real checks already: a `mise` task, a `Makefile` target, a package script, a pre-commit hook,
or a CI job. What is missing is a private place to name them.

## Goals and non-goals

**Why now:** running `implement` on one change in a repo that has not adopted good-vibes is the first-contact path for
every team we want to convince. It should end in a run with a real gate, not a flipped switch.

**Success looks like:**

- In a repo with no `good-vibes.toml`, a person puts checks in `good-vibes.local.toml` and the run starts. `git status`
  shows no new or changed file.
- Workers in the run worktree can run those checks with `good-vibes verify`.
- The refusal message and `good-vibes guide configure` lead with this path when the repo has no project config.
- Checks come from commands the repo already runs, and each one passes `good-vibes verify` before the run starts. No
  placeholder commands.
- `--print` and the start screen say whether the gate's checks come from project config, local config, or nowhere.
- The refusal stays on by default.

**Non-goals:**

- Hiding `changes/` and the ADR. That is `trial-mode`.
- Starter docs and front matter for a repo that is adopting. That is `adopt-existing-repo`.
- Guessing checks from the language in the binary. The agent reads the repo; the binary runs what it writes.
- Using the user layer (`~/.config/good-vibes/config.toml`) for checks. It applies to every repo, and checks belong to
  one.
- Letting local checks override the team's once the repo has a `good-vibes.toml`. Layers merge as they do today.

## Decision

```mermaid
flowchart LR
  subgraph Before
    R1[refused] --> P1[committed good-vibes.toml]
    R1 --> O1[require_checks false]
  end
  subgraph After
    R2[refused]:::new --> L[good-vibes.local.toml, git-excluded]:::new
    L --> G[gate and workers see the same checks]:::new
    R2 -.->|still allowed| O2[require_checks false]
  end
  classDef new stroke-width:3px
```

Make `good-vibes.local.toml` the home for checks when the repo has no `good-vibes.toml`:

- **Configure picks the target from the repo.** With a `good-vibes.toml`, `gv-configure` edits it as today. Without one,
  it writes checks to `good-vibes.local.toml`. The rest of the skill, reading the repo and running each check, stays.
- **The binary keeps the file private.** It adds `good-vibes.local.toml` to the repo's `info/exclude`, the same private
  ignore `trial-mode` uses, so nothing tracked changes.
- **Run worktrees see local checks.** `good-vibes verify` in a run worktree resolves checks the same way the run's gate
  does.
- **The refusal leads with the private path** when there is no project config, and keeps `require_checks = false` as the
  last option.
- **The plan names the source** of the gate's checks.

**Why this way.**

- The layer and the merge already exist. A local check is a check; what "a check" means does not change.
- Making the escape hatch harder does not help. A blocked person with no good path takes the bad one. A good path as
  short as the bad one is what moves them.
- Guessing checks from a language is cheap code with wrong answers. Reading the repo's scripts is ambiguous work, so it
  stays with the agent, and `verify` proves the result.

**Why `medium` complexity.** It touches the configure skill, the refusal text, git excludes, the plan output, and how
`verify` finds config in a worktree. Each part is small, but they must agree on which layer owns a check.

**Why `medium` risk.** A wrong target could write checks into the committed file. A missed exclude leaves the file in
`git status`. If worktree `verify` and the run's gate disagree, a worker passes checks the gate then fails, or the
reverse. Fixture repos with and without `good-vibes.toml` cover all three.
