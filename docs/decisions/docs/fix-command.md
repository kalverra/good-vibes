---
id: adr-fix-command
title: Add a fix command for mechanical drift
type: decision
summary: Add `good-vibes fix`, one command that rewrites every mechanical drift good-vibes can name, and run it in the implement gate and the pre-commit hook before any check reports.
area: docs
touched:
    - .agents/skills/gv-configure
    - .agents/skills/gv-design
    - .agents/skills/gv-docs
    - .agents/skills/gv-implement
    - .agents/skills/gv-propose
    - ARCHITECTURE.md
    - GLOSSARY.md
    - good-vibes.toml
    - internal/cli
    - internal/closing
    - internal/config
    - internal/docs
    - internal/fix
    - internal/gitx
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/templates
    - internal/templates/files
    - internal/templates/files/hooks
    - internal/templates/files/skills/configure
    - internal/templates/files/skills/design
    - internal/templates/files/skills/docs
    - internal/templates/files/skills/implement
    - internal/templates/files/skills/propose
related:
    - agent-access
    - architecture
    - commands
    - config
    - doc-front-matter
    - docs-site
    - git-hooks
    - glossary
    - living-docs
    - markdown
    - orchestrated-runs
    - run-state
closed: "2026-12-03"
---

# Add a fix command for mechanical drift

## Context

Some failures have one right answer and no judgment in them: a missing final newline, a Markdown line that should wrap,
a stale `docs/llms.txt`, a generated doc region that drifted. Today the binary reports these and leaves the rewrite to
an agent. Each report costs a turn: the gate fails, the worker reads the log, edits one file, and the gate runs again.
The agent's attention goes to newlines instead of the change.

The pieces to fix these exist, but they are scattered:

- Formatters run as `fix = true` checks, but only in projects that wrote them into config. A fresh project's gate has no
  fixers at all.
- `docs index`, `docs generate`, `docs dates`, and `docs lint --fix` each rewrite one kind of file. `check` only warns
  or fails, and the final gate is the only place the generated checks run. A worker learns of drift last.
- The pre-commit snippets run `check --fast`, which reports and never rewrites.

`docs/llms.txt` is the worst case. Parallel lanes and stacked runs each regenerate it in their own worktree, and the
file is derived from every doc's front matter, so two branches that add a doc always conflict on it. An agent then
merges a generated file by hand, or reverts a line the generator should own. The parallel-phases ADR already noted this
and left it as a follow-up: every conflict costs an integration round.

```mermaid
flowchart LR
  WORKER[worker edits] --> GATE[gate / hook]
  GATE -->|reports drift| LOG[failure log]
  LOG --> AGENT[agent fixes by hand]
  AGENT --> GATE
  LANES[two lanes] -->|each regenerates| LLMS[llms.txt]
  LLMS -.->|merge conflict| AGENT
```

## Goals and non-goals

**Why now:** The loop above repeats on nearly every run, and every repeat spends tokens on work code does for free. It
is the cheapest quality win left: it moves work from the agent to the binary, which is the project's core rule.

**Success looks like:**

- One command, `good-vibes fix`, rewrites every mechanical drift the binary knows: derived docs files such as
  `llms.txt`, generated doc regions, ADR summaries, closed dates, and the project's configured formatters.
- Fix is idempotent, writes only files it owns or a configured formatter owns, and prints what it changed.
- The implement gate runs fix first by default, so the worker sees only failures that need thought.
- The pre-commit snippets run fix and restage what it changed.
- A merge that conflicts only on a derived file resolves by regenerating it, never by three-way merge or by hand.

**Non-goals:**

- Fixing anything that needs judgment: prose quality, summary wording beyond the existing one-sentence rewrite, design
  content, or test failures.
- Replacing a project's formatters. Fix runs the ones config names; it does not bring its own.
- Changing what `check` reports, or making `check` write files. Check stays read-only.
- A new merge driver or git configuration on the user's machine.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[worker edits] --> B2[gate reports drift]
    B2 --> B3[agent rewrites by hand]
    B3 --> B2
  end
  subgraph After
    A1[worker edits] --> A2["good-vibes fix"]:::new
    A2 --> A3[gate reports judgment only]
    A4[pre-commit hook] --> A2
    A5[lane merge conflict] --> A2
  end
  classDef new stroke-width:3px
```

Add `good-vibes fix` as the one place that rewrites mechanical drift. It gathers the fixers that already exist, the docs
index and type maps, generated regions, ADR summaries and dates, and the configured `fix = true` formatters, and runs
them in a fixed order with a short report. Then wire it in at three points: the implement gate runs it ahead of the
reading checks with no config needed, the pre-commit snippets run it and restage, and the lane and landing merges run it
when only derived files conflict, so `llms.txt` is rebuilt from the merged docs and never merged line by line.

**Why this way.** The binary already knows which drift has one right answer, so it should own the rewrite and leave the
agent only what needs thought. A single command beats more flags on each `docs` subcommand because hooks, the gate, and
merges all need the same set in the same order, and one name is easy to put in an agent prompt. Making `check --fix` was
rejected: check is the read-only contract that CI and `--fast` rely on, and a flag that writes would blur it. Resolving
`llms.txt` conflicts with a git merge driver was rejected because it needs per-machine setup that a worktree run and a
fresh clone do not have.

**Complexity is `medium`** because the work coordinates several seams: the existing docs fixers, the gate's fixing
checks, hook snippets, and integration, and the fix order must stay consistent across them.

**Risk is `medium`** because fix writes files unattended, and a wrong write is mostly caught by the next check or by
idempotence tests; the merge-conflict path touches git state, which unit tests model only partly.

**Architecture amendment.** `ARCHITECTURE.md` needs a line on `cli` and `docs`: `check` reports and stays read-only, and
`fix` is the one command that rewrites derived and mechanical files.

## Alternatives considered

- **Add `--fix` to `check`:** Fewer commands, but it makes the read-only gate and CI contract write files. Rejected for
  a separate `fix`.
- **Tell agents to run `docs index` and the formatters in the skills:** Costs prompt space and still depends on the
  agent remembering. Rejected: code should run what code can run.
- **A git merge driver for `llms.txt`:** Resolves the conflict at the source, but each clone needs setup that run
  worktrees skip. Rejected for regenerate-after-merge.
- **Stop committing `llms.txt`:** Removes the conflict, but the map is a read-first artifact for agents on a plain
  checkout, so it must exist in the tree. Rejected.

## Overview

```mermaid
flowchart LR
  G["gv-fix gate check<br/>added in code, auto_fix defaults on"] --> F
  H["pre-commit snippet<br/>fix --fast --stage"] --> F
  P["person or agent"] --> F
  F["good-vibes fix"] --> S["ADR folders -> summaries -> dates -><br/>Markdown -> configured fixers -><br/>generated regions -> docs index"]
  S --> I["derived outputs:<br/>llms.txt, areas/*.txt, nav"]
  S --> W["wrote &lt;path&gt; / ok<br/>--stage restages owned or staged paths"]
  M["lane landing / base sync"] --> D["fix.Derived"]
  D --> I
  M -->|"only derived conflicted"| L["land or sync, no integration round"]
  M -->|"mixed conflict"| R["worker resolves hand-written paths;<br/>the next fix regenerates derived ones"]
  F -.->|"check stays read-only"| C["check: reports only"]
```

`fix.IsDerived` is the single predicate that classifies derived files. The stager, lane landing, base sync, and forecast
all call it, so staging and merge-time regeneration cannot drift apart.

## Consequences

- **Easier:** a worker's gate now fails only on work that needs judgment. Newlines, stale maps, drifted regions, and
  summary shape are rewritten before the reading checks run.
- **Easier:** every repo gets the gate step from the binary. `init` and `update` add no `gv-fix` entry, and a project
  that pins its own `gv-fix` check keeps it.
- **Easier:** two lanes that both add a doc land with no integration round. The conflict in `llms.txt` is regenerated
  from the merged docs instead of merged by hand, and a forecast no longer warns about it.
- **Easier:** commits get the rewrite too. The three hook snippets run `fix --fast --stage` before `check --fast`, so a
  cleanly staged file or a derived file is restaged with the fix, while a partial stage is listed and left alone.
- **Harder:** one more unattended writer. A wrong write or a wrong ADR move reaches the docs tree without a person in the
  loop; the defenses are byte-compared writes, idempotence tests, and the next reading check.
- **Harder:** the gate is slower. `--fast` drops the generated-region step and `Paths` skip the row when no doc changed,
  but the per-turn gate now has a fix row on runs that touch Markdown.
- **Harder:** the built-in row depends on the installed binary. `gv-fix` calls `good-vibes` from `PATH`, so a run driven
  by a newer source build can fail the row with an unknown-command error unless the project overrides it by name.
- **Revisit:** how the built-in check finds its binary, and whether a mixed sync should name the derived files it
  regenerated in its verification summary.

## Alternatives considered

- **`check --fix`:** would keep one command, but it makes the read-only contract that CI and `--fast` rely on write
  files. Rejected for a separate `fix`; `check` still reports only.
- **A git merge driver for `llms.txt`:** fixes the conflict at its source, but every clone and run worktree would need
  per-machine setup. Regenerate-after-merge needs none.
- **Stop committing `llms.txt`:** removes the conflict but takes away the read-first map an agent needs on a plain
  checkout. Rejected; the file stays in the tree.
- **Have agents run `docs index` and the formatters from the skills:** spends prompt space and still depends on the
  agent remembering. The binary owns the rewrite instead, and the skills only say to call it.
- **Run the configured fixers from inside the built-in check:** the gate already runs every `fix = true` check in config
  order with its own path guard and records, so a second run would double every formatter. The built-in passes
  `--no-checks`; a person or hook still gets them.
- **Resolve derived conflicts during checkpoint rebase:** needs tree surgery on trees that are not checked out, to save a
  worker turn the existing fold into a sync already avoids.
- **Have `update` edit the hook manager's file:** would make upgrades complete, but the file belongs to the project and
  the person and comes in three formats. A bad rewrite breaks every commit, so `update` prints one notice and writes
  nothing.
- **Write a `gv-fix` check into `good-vibes.toml` at `init`:** every existing repo would still need a migration, and a
  later command change would need another. A check added in code follows the binary.

## Implementation notes

- The plan described staging as an `Options.Stage` flag. It lives in a `fix.Stager` built before `Run`, because the rule
  needs a pre-run snapshot of unstaged edits, and only the ADR-folder step knows which new path replaces a removed one.
- The plan said a mixed conflict saves only the hand-written paths. `IntegrationProblem` gained a `Derived` list as well,
  because the integration prompt names those files and a resume must show the same line.
- The stager first classified derived files by the index step's written paths, since `IsDerived` landed a phase later.
  Phase 3 replaced that with the shared predicate — the two rules would have disagreed on a file the index did not
  rewrite this run.
- `VerifyConfig` is shared by `implement.verify` and `implement.final.verify`, so the new `auto_fix` switch also exists
  as `implement.final.verify.auto_fix`. The per-turn key stays the master switch; the final key can turn the step off
  for the final gate alone.
- `lefthook` runs commands by `priority`, not file order, so the snippet sets a priority that keeps `fix` ahead of
  `check`. Line order alone would not guarantee it.
- With `implement.verify.auto_fix = false`, the conflict split still keeps the worker from being asked to resolve a
  derived file, but the file keeps its conflict markers until someone runs `good-vibes fix`.
- A nil changed set means "no filter", so a project that is not a git repository gets a whole-tree Markdown pass rather
  than an error. `--stage` scopes the same steps to the staged set.
- `fix.IsDerived` treats any `.txt` file under the docs root whose parent folder is named `areas` as derived. A
  hand-written file placed there would be overwritten on conflict; that location is already outside the convention the
  index writes.
- `update`'s hook notice matches the literal commands `good-vibes check` and `good-vibes fix`. A wrapper that hides
  either command inside another tool would not be seen.

## Follow-ups

- Have the built-in `gv-fix` check call the running executable's own path instead of `good-vibes` from `PATH`, so a
  source run never fails the row with an unknown command.
- Add the derived files a mixed sync regenerates to `Sync.Resolved`, so the final verification summary names them.
- Broaden `hookNotices` past the literal `good-vibes check` and `good-vibes fix` strings, covering wrapped commands
  such as `pnpm exec good-vibes check`.
- Make `check` warn when a `.txt` file under the docs `areas/` folders is not one the index writes, so a hand-written
  file there is caught before a conflict overwrites it.
- Cover the `auto_fix = false` mixed-conflict path in a run-level test that asserts the marker stays until `fix` runs,
  so the documented limit is pinned rather than only described.

## Docs checked

- docs/concepts/living-docs.md — still true: it says `check` warns on stale maps and `docs index` writes them; `fix` also writes them, only when the project keeps an index, which matches the doc's opt-out wording. (claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: it describes the stub and repo-skill mechanism, not the skill text the diff edited. (claude@claude-sonnet-5-5)
- docs/guides/docs-site.md — still true: the `init --site` steps are unchanged; the new `hooks print` pointer line does not touch them. (claude@claude-sonnet-5-5)
- docs/reference/doc-front-matter.md — still true: field and lint rules are unchanged, and `docs area sync` and `docs lint --fix` still do what it says. (claude@claude-sonnet-5-5)
- docs/reference/run-state.md — updated
