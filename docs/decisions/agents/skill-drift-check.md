---
id: adr-skill-drift-check
title: Tell a repo when its good-vibes skills are out of date
type: decision
summary: good-vibes warns when a repo's skills or AGENTS.md block are older than the binary, and when the binary is older than the repo's copies, so a new flow rule reaches every repo.
area: agents
touched:
    - .agents/skills/gv-analyze
    - .agents/skills/gv-areas
    - .agents/skills/gv-close
    - .agents/skills/gv-configure
    - .agents/skills/gv-design
    - .agents/skills/gv-docs
    - .agents/skills/gv-docs-prune
    - .agents/skills/gv-implement
    - .agents/skills/gv-propose
    - AGENTS.md
    - GLOSSARY.md
    - internal/check
    - internal/cli
    - internal/managed
    - internal/templates
related:
    - agent-access
    - change-lifecycle
    - commands
    - docs-site
    - getting-started
    - git-hooks
    - glossary
    - implement-sessions
closed: "2026-12-04"
---

# Tell a repo when its good-vibes skills are out of date

## Context

good-vibes carries its rules to agents in two ways:

- **The binary.** Prompts, config defaults, lint rules, and `good-vibes guide` text update when a person upgrades.
- **Copies in each repo.** `init` writes the skills into `.agents/skills/` and the flow summary into a managed block in
  `AGENTS.md`. Only `good-vibes update` refreshes them.

Nothing tells a person when `update` is due. Every repo on this machine that uses good-vibes shows the cost:

| Repo | Repo skills | `gv-design` matches the binary |
|---|---|---|
| good-vibes | 9 | yes |
| parlay-club | 9 | no |
| todoist-jira-sync | 9 | no |
| agents-personal | 7 | no |
| pr-triage | 7 | no |
| agents | 6 | no |
| testrig | 5 | no |

All six other repos run an older design skill, and four are missing skills the binary ships. A planner in those repos
follows rules this repo has already replaced. `docs-for-their-readers` changes how every repo writes and reads docs.
Most of that change lives in skills and the managed block, so without a signal it reaches no repo but this one.

The opposite drift exists too. A teammate whose binary is older than the repo's copies would downgrade them by running
`update`. Nothing warns them either.

```mermaid
flowchart LR
  BIN[binary vN] -->|update, only when someone runs it| REPO[repo skills and AGENTS.md block: vN-k]
  REPO --> AGENT[planner and worker follow old rules]
  OLD[teammate binary vN-j] -.->|update would downgrade| REPO
```

## Goals and non-goals

**Why now:** the team release invites more repos, and `docs-for-their-readers` is the first change whose value depends
on reaching them. Every later flow change has the same need.

**Success looks like:**

- `good-vibes check` warns when a repo skill or the `AGENTS.md` managed block is older than the binary's copy. The
  finding names `good-vibes update` as the fix. Hooks and CI already run `check`, so the warning shows up without anyone
  looking for it.
- `check` warns the other way too. When a repo copy is newer than the binary, it tells the person to upgrade the binary,
  and `update` refuses to downgrade without a flag.
- `implement` prints the same notice before a run, so a run never starts silently on old skills.
- A repo that uses the `guide` stubs instead of repo skills sees no finding, since the binary serves its rules.
- This repo and the six repos above are brought current as part of rollout.

**Non-goals:**

- Updating skills automatically during `check`, `fix`, or a run. `update` overwrites files, and a person should choose
  when.
- Supporting hand-edited repo skills. `update` already overwrites them, and a repo-specific rule belongs in `AGENTS.md`
  outside the block, or in a lens.
- Checking skills a repo wrote itself, outside the `gv-` set.

## Decision

Stamp every copy good-vibes writes with the version of the binary that wrote it, and compare that stamp with the running
binary. Each copy is a repo skill or the managed block.

```mermaid
flowchart LR
  subgraph Before
    B1[init or update] --> B2[repo copies, unstamped]
    B2 --> B3[check: nothing]
  end
  subgraph After
    A1[init or update] --> A2[repo copies stamped with the writer's version]:::new
    A2 --> A3{check and implement compare with the binary}:::new
    A3 -->|older| A4[warn: run good-vibes update]:::new
    A3 -->|newer| A5[warn: upgrade the binary; update refuses to downgrade]:::new
    A3 -->|same| A6[quiet]
  end
  classDef new stroke-width:3px
```

**Why a version stamp and not a content compare.** A content compare cannot tell which side is newer. It would tell a
teammate on an old binary to run `update`, which would downgrade the repo. A stamp answers both directions with one
comparison. A missing stamp counts as older.

**Why a warning and not an error.** An out-of-date skill is a gap in rules, not a broken repo. A warning shows in every
`check` and hook without blocking a commit. A team that wants a hard stop can already set `min_version`.

**Why `medium` complexity.** It touches the templates that write the copies, the update path, `check`, and the implement
pre-run notice. The one subtle point is comparing versions for development builds, which have no release version.

**Why `low` risk.** The new findings are warnings, and the stamp is one line in files good-vibes already owns. A wrong
comparison shows up at once as a spurious warning in this repo's own `check`. Unit tests cover the older, newer, equal,
missing, and development-build cases.

## Overview

Every copy good-vibes writes now carries the version that wrote it, and one package both writes and judges those copies.

```mermaid
flowchart LR
  INIT[init] --> W[managed.Copies and Stamp]
  UPD[update] --> W
  W --> SK[repo skills:<br/>body plus version comment]
  W --> AG[AGENTS.md block:<br/>body plus versioned notice]
  SK --> INS{managed.Inspect<br/>body first, stamp second}
  AG --> INS
  BIN[running binary version] --> INS
  INS -->|older, missing, edited, differs| CHK[check: one managed-* warning per state]
  INS -->|newer| CHKN[check: managed-newer advice to upgrade]
  INS --> NOTE[implement: note: lines on stderr]
  INS -->|newer and no flag| REF[update refuses before writing]
  CHK --> HOOK[git hooks and CI]
```

`check` runs the comparison in the full, slug, and `--fast` paths. `implement` prints the same findings before the plan
or start screen. `update` refuses a downgrade unless `--allow-downgrade` is passed. Copies under a copied
`.claude/skills` folder are judged too, and their advice names `update --harness claude`.

## Consequences

- **Easier:** drift now shows where people already look. Hooks and CI run `check`, so an old repo warns without anyone
  asking, and an implement run states the problem before it starts.
- **Easier:** each warning is one line per state and names the fix, with singular or plural wording, `no stamp` for
  pre-stamp copies, and the harness flag for copied harness skills.
- **Easier:** `update` cannot silently downgrade a repo written by a newer release; it refuses before creating or
  touching anything.
- **Easier:** one `managed` package defines the copies, the stamp, the block wrapper, and the "equal body keeps its
  stamp" rule, so writers, `check`, `implement`, `update`, and the test helpers cannot drift apart.
- **Harder:** every existing repo reports a warning once until someone runs `update`, and the first such update rewrites
  all copies once to add stamps even when the text already matches.
- **Harder:** a `dev` or commit-hash build cannot order itself against a differing copy. It reports `differs` with
  conditional advice, and this repo's own `dev` stamps stay in place until a release changes the text.
- **Harder:** plain `update` still leaves an existing copied harness skill alone, so that user must know about
  `--harness claude`; the harness path and advice are specific to Claude's folder.
- **Revisit:** a warning's skill count includes copied harness skills, so "3 skills" can mean repo skills plus harness
  copies rather than three `.agents` skills.
- **Revisit:** a stamp records the version that last changed the text, not the last binary to run `update`; a current
  copy can carry an older stamp by design, which may read as stale.
- **Revisit:** `--allow-downgrade` applies to the whole repo and the refusal names only one newer stamp when copies came
  from more than one newer release.

## Alternatives considered

- **A committed record file with hashes, like the Herdr mod.** It would add a file every repo carries and every merge
  touches. An inline stamp travels with the copy it describes and needs no extra file.
- **Comparing stamps alone.** A local or commit-hash build would warn on every repo whose text already matches. The
  body-first comparison keeps the common case quiet and reads the stamp only to choose a direction.
- **A front matter key for the stamp.** Harnesses parse skill front matter, and an unknown key could make one reject the
  skill. An HTML comment is inert.
- **One warning per file.** Nine skills would mean nine lines in every hook. Grouping by state says the same thing in
  one line per state.
- **Updating the copies automatically during `check`, `fix`, or a run.** `update` overwrites files, so a person chooses
  when that happens.
- **Failing the check instead of warning.** Out-of-date skills are a gap in rules, not a broken repo, and blocking a
  commit would be too strong; a team that wants a hard stop can set `min_version`.
- **Changing plain `update` to refresh copied harness folders instead of naming the flag.** The round-1 fix kept
  `update`'s existing behavior and made the message truthful, which was the smaller change.

## Implementation notes

- The design said an equal unstamped body could stay untouched. That left this repo's copies unstamped, so phase 2
  changed `update` to add a stamp when the body matches but no stamp exists. An existing stamp still stays on an
  unchanged body. The test and the design's risk and verification sections were corrected.
- The round-1 review found two message bugs in the first implementation: unstamped copies printed a blank version, and
  copied harness skills advised a plain `update` that never refreshes them. The messages now say `no stamp` and
  `update --harness claude`, with tests for both.
- The same review found the `AGENTS.md` block format and the write decision repeated in `cli`, `managed`, and two test
  helpers. They now live in `managed.WrapBlock` and `managed.NeedsWrite`. That made the package's surface larger than
  the design sketched: `Body`, `WrapBlock`, `NeedsWrite`, `StampVersion`, `Report.WithState`, `IsHarnessPath`, and the
  block constants are exported.
- When several copies are newer, the refusal reports the first newer stamp it finds, which is enough to show the
  direction but not the full set.
- `docs/reference/commands.md` hit its line budget after the new prose; its `budget.max_lines` rose from 782 to 793
  across the tasks.
- Running `update` in this repo stamped the copies with `dev` because `go run` builds without a release version. A later
  semver binary leaves those stamps alone while the text matches.

## Follow-ups

- Run `good-vibes update` in the six repos the proposal names (`parlay-club`, `todoist-jira-sync`, `agents-personal`,
  `pr-triage`, `agents`, `testrig`) and confirm `check` is quiet in each; the rollout was not part of this change.
- Separate copied harness skills from repo skills in the warning subject, or call the group "copies", so a count cannot
  mix the two.
- Decide whether plain `update` should refresh an existing copied harness folder, removing the need for a harness flag
  in the warning.
- Generalize harness copy detection and advice beyond `.claude/skills` when another harness copies skills instead of
  linking them.
- Report every distinct newer version in the `update` refusal, or list them, when copies came from more than one newer
  release.
- Revisit the advice for `differs` under a `dev` or commit-hash binary now that the local build case is common in this
  repo.

## Docs checked

- docs/concepts/change-lifecycle.md — still true: it describes change structure checks and the proposal-to-ADR flow; the
  managed-copy warning is documented in `docs/reference/commands.md` and `docs/guides/git-hooks.md`, and nothing here
  says `check` reads only change files. (claude@claude-sonnet-5-5)
- docs/guides/docs-site.md — still true: the `init.go` edits touch the skill and `AGENTS.md` writers, not the Hugo or
  MkDocs starters or `--site`, so the publishing steps hold. (claude@claude-sonnet-5-5)
