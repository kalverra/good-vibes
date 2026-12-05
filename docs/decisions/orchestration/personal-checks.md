---
id: adr-personal-checks
title: Satisfy the checks gate without adopting the repo
type: decision
summary: Let a person satisfy the checks gate from good-vibes.local.toml, so a repo that has not run init can still start a real orchestrated run.
area: orchestration
touched:
    - .agents/skills/gv-configure
    - internal/cli
    - internal/config
    - internal/gitx
    - internal/orchestrate
    - internal/templates/files/skills/configure
    - internal/tui
related:
    - agent-access
    - commands
    - configuration
    - getting-started
    - herdr
    - implement-sessions
    - orchestrated-runs
closed: "2026-12-05"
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

## Overview

A repo with no `good-vibes.toml` can now satisfy the checks gate with a private file. `implement` hides that file and
the run state in `info/exclude`, the gate and the worker's `verify` read the same checks, and every surface points at
the local file first.

```mermaid
flowchart LR
  subgraph Before
    B1[implement] --> B2{any check?}
    B2 -->|no| B3[refused]
    B3 --> B4[committed good-vibes.toml]
    B3 --> B5[require_checks = false]
    B4 -.-> B6[team sees tracked file]
    B5 -.-> B7[no evidence]
  end
  subgraph After
    A1[implement] --> A2{any check?}
    A2 -->|no| A3[refused, local file first]
    A3 --> A4[good-vibes.local.toml]
    A1 --> A5[EnsureExcluded]
    A5 --> A6[info/exclude: run state + local file]
    A4 --> A7[gate]
    A4 --> A8[worker verify in run worktree]
    A7 --> A9[same checks]
    A8 --> A9
    A1 --> A10[checks from line in --print and start screen]
  end
```

## Consequences

Easier:

- First contact works: a team can try an orchestrated run with real checks and leave `git status` empty.
- Workers in a run worktree can finally run the checks the prompt names, because `verify` reads the main checkout's
  local layer.
- The refusal, `--print`, and the start screen cannot disagree: one `adopted` fact flows from `HasProjectFile` through
  `StartRequest`, `StartInput`, and `StartChoice` into `GateChecksProblem`.
- An empty gate is visible before the run starts, because `--print` and the start screen name the layer the checks come
  from.
- The configure skill chooses the committed file only when the repo has one, so its report and its write target match.

Harder:

- `verify` is now the one command that reads another directory's local config in a run worktree. A maintainer must know
  that exception and why trial mode still stays off there.
- The unreleased `EnsureExcluded` helper means two changes (`personal-checks` and `trial-mode`) depend on the same git
  exclude convention; whichever lands second must reuse it rather than write its own.
- A person can still be fooled by a stale source line: the start screen's line describes the default choice even after
  they pick another profile.

Revisit:

- Whether the configure skill needs a code guard. The skill tells the agent not to create `good-vibes.toml` in an
  un-adopted repo, but nothing prevents it.
- Whether the `checks from` line belongs on the start screen at all while it can go stale on a profile change.

## Alternatives considered

- **Write the exclude from `config.Load`.** Rejected: loading config must not write files. `implement` is already the
  moment `.good-vibes/` appears.
- **Add a command that installs the exclude.** Rejected: the person runs `implement` anyway, and an extra step is a
  place to stop.
- **Save the checks in the run record.** Rejected: it freezes the gate's checks for the life of the run. The gate
  re-reads the main checkout on resume, and an earlier design would have made `verify` diverge from it.
- **Read local config from every worktree command.** Rejected: it breaks the `trial-mode` constraint that a run worktree
  must not see main's local file. Only `verify` sets `LocalDir`.
- **Have the binary guess checks from the repo's language.** Rejected: the answer is ambiguous, and a wrong command
  passes or fails for the wrong reason. The agent reads the repo; `verify` proves each command.
- **Send an un-adopted person to `gv-configure` on the committed file.** Rejected: it adds a tracked file the team sees
  in review, and the skill is not installed without `init`.
- **Turn off `require_checks`.** Rejected as a default: a run with no evidence reports a pass it did not earn. It stays
  as the last option in the remedy.

## Implementation notes

- The design said `LocalDir` is the project joined with the worktree-relative project path. Run worktrees are rooted at
  the project, so that path is always empty and `verifyRoots` already yields the main project folder. `verify` sets
  `LocalDir` to that value directly, and the design was corrected.
- `EnsureExcluded` runs `check-ignore` and `ls-files` from the repo root because pathspecs resolve against the current
  directory. The entries it writes keep their leading slash so they stay anchored to the root.
- `implement` skips the exclude call entirely when the project is not inside a git work tree, so a session outside git
  gets no warning. A failed write inside git warns and the run still starts.
- `EnsureExcluded` skips entries git already ignores or tracks, and repeat calls do not rewrite the file. `--print`
  writes nothing.
- A resumed `--print` does not print the `checks from` line. A resume runs the checks saved at start while the loaded
  config describes the current tree, so the line could contradict `final verify`.
- `Loaded.ChecksFrom` falls back to the origins in `implement.risk.*.final.verify.checks` when the effective final list
  has checks but no `implement.final.verify.checks` origin, so a risk overlay names its own file.
- A good-vibes project in a subdirectory still cannot be found from its run worktree: `verifyRoots` resolves the run
  store from the main repo root, not the project subdirectory. When the store lookup fails, no local override is set, so
  nothing changed for that case.
- The local origin label stays `good-vibes.local.toml`, shown relative to `LocalDir`, so a run worktree does not report
  an absolute path.

## Follow-ups

- Keep the start screen's `checks from` line in sync when a person switches profiles in the picker, or drop it from the
  screen and keep it in `--print`.
- Resolve run worktrees for a good-vibes project in a subdirectory so `verify` there can read the main checkout's local
  checks; today the store lookup fails and no override applies.
- Decide whether the binary should refuse to create `good-vibes.toml` through the configure skill in an un-adopted repo,
  or keep the skill's instruction as the only guard.

## Docs checked

- docs/concepts/implement-sessions.md — updated
- docs/guides/agent-access.md — still true: it calls `configure` "the setup skill" and lists `gv-configure` as a stub
  for project setup. The diff only changes step 1 of that skill (pick `good-vibes.toml` or `good-vibes.local.toml`) and
  the report line. The doc does not describe what the skill writes, and the stub, `guide`, and version-stamp rules it
  covers are unchanged. (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: the `form.go` change adds one muted `checks from ...` line to the start-screen
  header beside the `⛔` gate line. This guide covers the Herdr panel, run wall, and telemetry, and never describes the
  TUI start screen header. The start-screen `⛔` and source line are documented in getting-started.md and commands.md,
  both of which the change updated. (docs:claude@claude-sonnet-5-5)
