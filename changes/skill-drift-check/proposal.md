---
slug: skill-drift-check
status: implementing
created: "2026-12-04"
summary: good-vibes warns when a repo's skills or AGENTS.md block are older than the binary, and when the binary is older than the repo's copies, so a new flow rule reaches every repo.
area: agents
complexity: medium
risk: low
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
