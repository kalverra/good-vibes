---
id: adr-update-command
title: Add a safe repository update command
type: decision
summary: Add a dedicated repository `update` command with the same optional harness selection as `init`.
area: agents
closed: "2026-11-18"
---

# Add a safe repository update command

## Context

A new good-vibes release can contain new agent instructions and skills, but an installed repository has no clean upgrade
path. Plain `init` refreshes the managed agent-instructions block while leaving existing skills stale. `init --force`
refreshes those skills, but also replaces the project's configuration and other starter files. Choosing between stale
agents and lost project settings makes every release harder to adopt.

## Goals and non-goals

**Success looks like:**

- One `good-vibes update` command refreshes the managed agent-instructions block and every embedded repo skill.
- The existing legacy-skill migration still runs, so an update handles old names as well as changed content.
- An optional harness selection refreshes that harness's repo-level skill links in the same command.
- Updating deliberately replaces locally edited repo skills with the latest embedded versions.
- Project configuration, hand-written agent instructions outside the managed block, living docs, and other project files
  stay untouched.
- Repeating the command is safe and reports unchanged files accurately.

**Non-goals:**

- Installing or upgrading the good-vibes binary itself.
- Changing `init`, `--force`, or user-level skill stubs.
- Updating project-owned high-level docs or docs-site files.
- Preserving locally edited repo skills; people choose `update` when they want the embedded versions.

## Decision

```mermaid
flowchart LR
  subgraph Before
    INIT[Plain init] -->|refreshes| AGENTS[Managed agent instructions]
    INIT -->|skips existing| SKILLS[Repo skills stay stale]
    FORCE[init --force] -->|overwrites| CONFIG[Project config and starter files]
  end
  subgraph After
    UPDATE[good-vibes update] --> NEWAGENTS[Latest managed instructions]:::new
    UPDATE --> NEWSKILLS[Latest embedded skills]:::new
    UPDATE --> LINKS[Selected harness links]:::new
    UPDATE -.->|never writes| SAFE[Project config and project-owned docs]
  end
  classDef new stroke-width:3px
```

Add a dedicated repository `update` command with the same optional harness selection as `init`. It reuses the existing
instruction merge, legacy migration, skill renderer, and harness linker, but uses update-specific overwrite behavior
only for repo skills. It does not write project configuration, starter docs, or site files.

A dedicated command is clearer than another `init` flag: setup creates a project, while update replaces a defined set of
managed agent assets. Reusing the current writers keeps one source of truth and avoids a second implementation of skill
migration and linking. Unlike broad `--force`, the command makes the update safe to recommend after every release.

The `easy` rating fits because this adds one CLI composition over existing local writers and tests, without changing the
change lifecycle, storage, configuration model, or orchestration.

## Consequences

Upgrading a repo got easier. `good-vibes update` is now the one command to run after installing a new binary: it
refreshes the managed `AGENTS.md` block, migrates legacy bare skill folders, replaces repo skills with the embedded
versions, and optionally relinks a harness, all without rewriting `good-vibes.toml`. The output separates `created`,
`updated`, and `unchanged`, so a repeat run shows that nothing moved. The old choice between stale skills and lost
project settings is gone, and the CLI test pins the preservation side byte for byte, so the boundary is enforced rather
than promised.

Three things got harder. One writer now carries two contracts: init keeps create-or-skip, update replaces. The refresh
choice threads through `writeSkills`, and the update writer sets `force`, so every future file added to `runUpdate`
inherits overwrite behavior unless someone chooses otherwise. Locally adapted repo skills are lost on every update, and
legacy migration makes that loss broader: the prose migration preserves is replaced by the refresh in the same run. And
the command surface grew, so `init` and `update` must stay visibly distinct in help, the generated table, and the guides
or people will reach for `--force` again.

We would revisit the replacement rule if repos start treating skills as project files. Nothing records which skill bytes
came from which release, so there is no base for a merge, and today the only honest options are "take the embedded text"
or "keep the edit". If the second becomes common, update needs a recorded base or a supported override, not a quieter
rewrite.

## Alternatives considered

**Use `init --force` as the upgrade path.** Rejected. It refreshes skills, but it also replaces the project config, lint
config, high-level docs, and site files. That makes an ordinary upgrade cost project settings, which is the problem the
change exists to remove.

**Add a refresh flag to `init` instead of a command.** Rejected. Setup creates a project; update replaces a defined set
of managed assets. A flag would give `init` two meanings and hide the safe path behind a modifier people have to know
about. A named command can be recommended after every release without hedging.

**Write a second skill walker and linker for update.** Rejected. `ensureAgents`, `migrateSkills`, `writeSkills`, and
`linkSkills` already encode the ownership rules. Reusing them keeps one source of truth; only `refreshFileBytes` is new,
and it is reusable if another command needs the same reporting.

**Preserve or merge hand-edited repo skills during update.** Rejected. `update` is the deliberate choice to take the
embedded versions, and a merge needs a base version that good-vibes does not record. A two-way merge would guess, and a
silent guess makes skill drift harder to reason about than a clean replacement with a visible `updated` line.

**Keep the prose that legacy migration preserves.** Rejected for update, kept for init. Migration preserves edits so
`init` does not discard them, but leaving them after an explicit update would ship stale skills under a new name. The
refresh runs immediately after migration on purpose.

**Give `update` a `--force` flag.** Rejected. `update` already is the confirmation that repo skills may be replaced. A
force flag implies updates are normally non-destructive and invites people to run it without reading the output.

## Implementation notes

The design described forced replacement only for migration's harness-link handling and selected links. The
implementation sets `force` on the whole update writer. Behavior matches today because update calls only the agent
block, migration, skill refresh, and linking, and `refreshFileBytes` handles absence and equality itself before falling
back. The risk is future work: any init-style step added to `runUpdate` will overwrite by default, and the preservation
test covers the paths it knows, not new ones. A step that writes a project-owned file needs its own test.

Refreshes compare exact bytes. A skill reformatted by an editor, a line-ending conversion, or a formatter that touches
`SKILL.md` reads as `updated` and gets replaced, so the reported state means "differs from the embedded text", not "was
hand edited". That is the intended reading, but the output cannot tell the two apart.

Preservation is by path, not by inode. The refresh reads and writes through the skill path, so a repo skill that is a
symlink to a file elsewhere has its target rewritten. Harness link loops are still guarded, but a hand-made symlink is
not. Projects that share one skill file across folders should keep it outside `.agents/skills`.

`--harness` still accepts only `claude`, and `runUpdate` passes the constant rather than the selected value to
`linkSkills`. That is fine while one harness validates, but adding a name to the validation table alone would silently
link the wrong folder. `init` has the same shape, so a fix belongs in both.

Update does not create `.gitignore`, `changes/`, `docs/`, or the high-level docs. In a repo without them it writes
`AGENTS.md` and the skills and stops, which is the intent, but it also means a half-installed repo is not repaired by
`update`; `init` still owns starter structure. The `--help` text, command reference, and getting-started guide all state
the lossy side of the contract, so the warning travels with the command instead of living only in release notes.

## Follow-ups

- Add a `--dry-run` or `--check` mode to `update` that reports `created`, `updated`, and `unchanged` without writing, so
  people can preview lost hand edits and CI can fail on stale managed files.
- Decide whether `update` should also refresh user-level skill stubs. The proposal left them out, so an upgrade still
  needs `skills install` for harnesses that read the user folder; either include them behind a flag or document the
  two-step upgrade in the getting-started guide.
- Replace the managed block notice text, which still reads "Managed by `good-vibes init`", with a neutral "Managed by
  `good-vibes`" so update users are not pointed at the wrong command. This touches the golden tests and this repo's own
  `AGENTS.md`.
- Extend `--harness` beyond `claude` and pass the requested harness to `linkSkills` instead of the hardcoded constant,
  changing `init` and `update` together so the two commands cannot drift.
- Watch for repos that adapt repo skills locally. If hand edits turn out to be routine, propose a recorded base version
  or an explicit keep-edits path rather than letting people avoid `update` entirely.

## Docs checked

- docs/guides/docs-site.md — still true: it covers `init --site` and `init --force` skipping generator files. The diff
  changes neither; `update` never writes site files. (claude@claude-sonnet-5-5)
