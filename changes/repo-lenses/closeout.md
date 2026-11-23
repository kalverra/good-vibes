# Close-out

## Overview

A repo now declares a lens once in config and points it at a Markdown guidance file. One loader feeds every stage, so
the scaffold, `check`, the three reviewer prompts, and the ADR cannot disagree.

```mermaid
flowchart LR
  CFG["config: lenses table<br/>title, guidance, stages"] --> LOAD[lens.Load]
  FILE["repo-owned guidance file"] --> LOAD
  LOAD -->|proposal| P["propose: section after Decision"]
  LOAD -->|design| D["design: section before TODO"]
  LOAD -->|"proposed, accepted, designed"| K[check: section must hold prose]
  LOAD -->|review| R["reviewer, handoff-reviewer,<br/>final reviewer: Lens block in .Context"]
  P --> ADR["done: extra proposal<br/>sections kept in the ADR"]
```

## Consequences

- **Easier:** one declaration covers authoring, checking, and review. A repo states a concern once and every stage reads
  the same list, so they cannot drift apart.
- **Easier:** `propose` and `design` place the section and its guidance, so an author no longer has to remember the
  repo's extra question at each stage.
- **Easier:** `check` catches an unfilled lens section while the document is still being written, instead of a reviewer
  finding it later.
- **Easier:** a lens lives with repo config and a repo file, so `good-vibes update` cannot overwrite it, and a repo with
  no lenses sees byte-identical output.
- **Harder:** `check` can only see prose. A one-line "Not relevant: why" satisfies it, so whether a threat model is any
  good still rests on the author and the reviewer, not the gate.
- **Harder:** review guidance copies into every reviewer prompt at run start, so long guidance costs tokens on every
  run.
- **Harder:** lens titles share a namespace with every flow-owned heading. A repo cannot use `Reviews`, `Overview`, or a
  close-out heading, and must rename a lens if a later release takes its title.
- **Harder:** every extra proposal section now reaches the ADR, so a section an author meant as scratch becomes part of
  the durable record.
- **Revisit:** status gating means a lens added after a change passed its stage is never enforced on that change. That
  is deliberate, but a repo cannot tighten an in-flight change.
- **Revisit:** whether the ADR should keep every extra proposal section or only the configured lens sections.

## Alternatives considered

- **A `lenses/` folder discovered by convention.** A folder name carries no title or stage list, and it adds a second
  place repo settings come from. Config already layers and validates.
- **Forking the proposal/design templates or the `gv-*` skills.** Overrides drift on every upgrade, `update` overwrites
  skills, and neither reaches `check` or the reviewers.
- **A request in `AGENTS.md`.** It asks the agent to remember and verifies nothing, so the section may simply be absent.
- **Extending `implement.review_context`.** It covers reviews only, is one flat list with no named concern, and adds
  neither a scaffold nor a finding.
- **A separate `.Lenses` template field.** Every reviewer override would need a new rule. Riding inside `.Context`
  reuses the override guard that already exists.
- **Checking lens sections at every status.** Adding a lens would fail every open change and every design a run owns.
- **A per-change opt-out in metadata.** The proposal rejected it: the section itself says "Not relevant: why" in a
  line, so no extra switch is needed.

## Implementation notes

- The plan under-counted the headings a lens title could collide with. It named the built-in proposal and design
  sections; the final gate found that `Reviews`, the `Goals` alias, and every close-out heading (`Overview` through
  `Follow-ups`, plus `Docs checked`) could also collide, and that two lenses could share one title. Config now rejects
  all flow-owned headings and duplicate titles. A config test builds a lens for every proposal, design, and close-out
  heading, so the repeated list cannot fall behind the section constants.
- `design` loads lenses only when it scaffolds. Confirming an existing design still succeeds with a broken guidance
  file; `check` is the one place that reports it. That keeps one source of truth, but a repo can confirm a design it
  cannot check.
- The reviewer block lives inside `.Context`, so it appears on a reviewer's first turn only. A resumed turn does not
  repeat the guidance, matching how `review_context` already behaves.
- `lens.Load` rejects guidance that holds `-->`, since it would end the scaffold's comment early. That also means
  guidance cannot hold an HTML comment.
- Guidance paths may be project-relative, `~/`, or absolute, so a shared guidance file can live outside the repo and
  travel with the machine rather than the repo.
- The ADR copy is config-free and stage-free: `done` reads the proposal body, so any extra `##` section survives whether
  or not a lens wrote it. A hand-written section whose heading matches a close-out section still renders twice, because
  nothing dedupes against close-out names; config now guards only lens titles.
- `check` treats an unclosed HTML comment as running to the end of the section, so an author who opens a comment and
  never closes it can hide prose from the lens check.

## Follow-ups

- Ship an example lens, such as a threat model, under `docs/lenses/` or in the starter docs so a repo has a model to
  copy. The proposal left examples for later.
- Decide whether `done` should skip or dedupe extra proposal sections whose heading matches a close-out section, with a
  test for the chosen behavior.
- Give guidance a size signal: a `check` warning or a config note when a guidance file is long enough to bloat every
  reviewer prompt.
- Decide whether a lens added mid-flight should apply to changes already past its stage, or whether repos need a
  `check` mode that enforces every stage.
- Load lenses on the `design` confirm path too, so a broken guidance file fails at confirmation rather than only at
  `check`.
- Consider repeating the lens block on resumed reviewer turns, or naming lenses in the resume prompt, if reviewers miss
  guidance they saw only on turn one.
