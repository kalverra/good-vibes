---
id: adr-skill-prefix
title: Prefix every good-vibes skill with gv-
type: decision
summary: Rename each embedded skill to `gv-<step>`.
area: agents
closed: "2026-11-17"
---

# Prefix every good-vibes skill with gv-

## Context

good-vibes ships five skills: `propose`, `design`, `implement`, `docs`, and `close`. In a repo they appear as `/propose`
and `/design`. Those are generic words. A user also has global skills, plugin skills, and project skills, and some of
them reach for the same words. When two skills share a name, the harness picks one and the user cannot tell which.

The names also hide where a skill comes from. Seeing `/implement` in a list, nobody can say whether it belongs to
good-vibes or to something else.

The user-level stubs already do half of this. `good-vibes skills install` writes `good-vibes-propose`, so the same step
has two names: `propose` in a repo and `good-vibes-propose` in `~/.claude/skills`. Neither is short, and neither is
consistent.

```mermaid
flowchart LR
  REPO[repo skills] -->|/propose /design /implement| USER[person]
  STUB[user-level stubs] -->|/good-vibes-propose ...| USER
  OTHER[global and plugin skills] -->|/implement ...| USER
  REPO -.->|name clash| OTHER
```

## Goals and non-goals

**Why now:** more skills are coming, starting with an analysis skill. Every new generic name adds another chance to
clash. The rename is cheap today and gets costlier as people build habits and docs pile up.

**Success looks like:**

- Every good-vibes skill is named `gv-<step>`: `/gv-propose`, `/gv-design`, `/gv-implement`, `/gv-docs`, `/gv-close`.
- A repo skill and its user-level stub share one name, so there is one name per step.
- Docs, templates, hints, and the agent instructions use the new names.
- A repo that ran `init` earlier moves to the new names with one command, with no stale folders left behind.

**Non-goals:**

- Renaming the CLI or its subcommands. `good-vibes propose` stays.
- Renaming change steps in the flow, the glossary, or the docs. The step is still "propose"; only the skill gets the
  prefix.
- Keeping the old names as aliases. This is a PoC; compatibility can break.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[skill: propose] --> B2[stub: good-vibes-propose]
  end
  subgraph After
    A1[skill: gv-propose]
    A2[stub: gv-propose]
    A1 --- A2
  end
```

Rename each embedded skill to `gv-<step>`. The user-level stub takes the same name, so the two stop diverging. `init`
writes the new names and removes the old good-vibes-managed ones it finds, so a repo upgrades by re-running `init`.
References in docs, hints, the embedded `AGENTS.md`, and the `guide` command change with it.

This beats two alternatives. Keeping the short names and fixing clashes one at a time leaves the "where is this from"
problem. A longer prefix such as `good-vibes-` is clearer but costs eight more characters on every use, and the user
types these names often; `gv-` is short and still says where the skill comes from.

The `effort` is `easy`: it follows one pattern across a known set of files, with simple verification and no state or
cross-package invariants. The only care needed is cleanup of old installs, and managed markers already mark which files
good-vibes owns.

## Consequences

- Every good-vibes skill shows one name in every harness: `gv-propose` through `gv-close`. A repo skill and its
  user-level stub share it, so a person types one spelling and a `gv-` name in a list says where the skill came from.
- `templates.SkillName` is now the only place that decides the name. `init`, `skills install`, the repo-skill hints,
  `guide`, the stub body, and the implement prompt all call it, so a new skill cannot drift into a second name.
- The step and the CLI keep their old names. `good-vibes guide propose` and `guide gv-propose` print the same text, and
  the unprefixed step still appears in usage and errors.
- A repo that skips `init` keeps `.agents/skills/<step>` folders. Good-vibes no longer looks there, so the repo-skill
  hints go loud instead of pretending the skill is found, and the old folders may still show in a harness list.
- Migration is cautious by design: a folder is moved only when its front matter names that step, and a harness link is
  removed only when it is the link or an exact copy that good-vibes wrote. Hand edits and foreign skills survive.
- Revisit the shared stub and repo-skill name if a harness double-lists them. The change relies on Claude Code letting
  the project skill win; OpenCode has not been checked by hand.

## Alternatives considered

- **Keep the short names and fix clashes one at a time.** The "is this good-vibes or someone else's" question stays
  open, and each new skill adds another generic name to collide.
- **Prefix with `good-vibes-`.** Clearer about origin, but eight more characters on a name people type often. `gv-` is
  short and still marks the source.
- **Rename the embedded folders to `gv-<step>`.** That would make `SkillNames()` return prefixed names and break the
  `guide <step>` contract, which the proposal keeps.
- **Leave the old folders and write new ones beside them.** Two copies of one skill would appear in every harness, the
  clash the change exists to remove.
- **Keep the old names as aliases.** A PoC can break compatibility, and aliases would keep the generic names listed.
- **Regenerate skills during migration.** `init` writes a skill only when missing, so a move is what preserves hand
  edits; regenerating would discard them.
- **Mark init-written repo skills so migration can prove ownership.** Existing installs carry no marker, so the marker
  cannot identify the folders that need moving. The front matter `name:` field is the signal instead.

## Implementation notes

- The design's harness-link rule was wrong in one detail. After the folder move an old `.claude` symlink dangles, so the
  link is compared by path rather than followed, and a copied folder is compared against the skill bytes from before the
  `name:` rewrite.
- Migration writes the new `.claude/skills/gv-<step>` link itself, even without `--harness`, so a repo with old links
  keeps a working one. `linkSkills` then reports that same link as `skipped ... (exists)` in the same run. The result is
  right; the output reads oddly.
- `init` still writes the embedded skill only when the file is missing, and `--force` overwrites. A moved skill keeps
  stale prose until someone edits it, which is why the `moved` line says to check its text. Do not use `init --force` to
  refresh a repo's skills.
- Ownership comes from `name: <step>`. A foreign skill that happens to use a step's name as its skill name is moved, not
  deleted, and every move is printed. When both names exist, `init` warns and deletes nothing.
- An unmarked `good-vibes-<step>` stub stays. Only marked stubs are removed, and `install` and `remove` still reject
  foreign files without `--force`.
- The docs sweep found old names outside the design's file list: `GLOSSARY.md`, which required the proposal's
  `amends: [glossary]`, plus `docs/reference/config.md`, `docs/reference/change-files.md`, and
  `docs/concepts/orchestrated-runs.md`. Leaving them would send agents to folders that no longer exist.

## Follow-ups

- Run the design's manual harness check: install the `gv-propose` stub beside `.agents/skills/gv-propose` in a scratch
  repo, then confirm Claude Code and OpenCode each list one `gv-propose` and load the repo copy. If a harness
  double-lists, make the stub description defer to the repo skill and name the harness in `docs/guides/agent-access.md`.
- Regenerate `docs/llms.txt` and `docs/decisions/llms.txt`. Both were stale at `HEAD` and still describe the propose and
  design skills by their old names, so `good-vibes check` warns once per map. Regeneration rewrites the decision section
  of the main map, so give it its own change.
- Fix `docs/guides/agent-access.md`, which says "the step is `gv-propose` in both places". The step is still `propose`;
  `gv-propose` is the skill name, and the proposal's non-goals keep the two apart.
- Refresh the repo's own `.agents/skills/gv-propose/SKILL.md` by hand to add the `depends_on` paragraph from the
  embedded template. The copy predates that paragraph, and `init --force` would discard the repo's other hand edits.
- Consider making `linkSkills` stay quiet about a link the migration just wrote, so one `init` run does not print both
  `moved` and `skipped (exists)` for the same step.

## Docs checked

- docs/concepts/implement-sessions.md — still true: it describes what the prompt carries (phase, rules, proposal,
  design, handoff) and never names a skill path; the prompt change only renames the skill it points at.
  (claude@claude-sonnet-5-5)
- docs/guides/docs-site.md — still true: it covers `init --site`, which this change did not alter; the new migration
  step runs before skill writing and does not touch site files. (claude@claude-sonnet-5-5)
