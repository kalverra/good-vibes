---
slug: skill-prefix
status: proposed
created: 2026-11-16
---

# Design: Prefix every good-vibes skill with gv-

## Context

Three places name a skill today, and they do not agree:

- The embedded skills live at `internal/templates/files/skills/<step>/SKILL.md`. `templates.SkillNames()` lists the
  folder names, and every caller treats a folder name as both the **step** and the skill name.
- `init` writes each skill to `.agents/skills/<step>/` and, with `--harness claude`, symlinks it into
  `.claude/skills/<step>` (a copy where symlinks fail).
- `skills install` writes user-level stubs named `templates.StubName(step)`, which is `good-vibes-<step>`.

The **step** is also a CLI argument: `good-vibes guide <step>` validates against `SkillNames()`. That use must not
change. Only the name a harness shows and loads changes.

```mermaid
flowchart TD
  EMB[embedded skills/step/SKILL.md] -->|SkillNames: step| INIT[init: .agents/skills/step]
  EMB -->|SkillNames: step| GUIDE[guide step]
  EMB -->|StubName: good-vibes-step| STUB[skills install: user stubs]
  INIT -->|symlink| CL[.claude/skills/step]
  HINT[hasRepoSkill step] -->|stat .agents/skills/step| INIT
  PROMPT[implement prompt] -->|names .agents/skills/implement| INIT
```

Constraints:

- `check`, `status`, and the run code never read skill folders, so the blast radius is `templates`, `cli` (init, skills,
  guide, hints), `implement` (prompt text), the embedded skill bodies, and docs.
- `good-vibes skills remove` and `install` touch only files with `templates.StubMarker`. Init-written repo skills carry
  no marker, so the migration needs another way to know a folder is its own.

## Approach

**One name function, two kinds of name.** Keep the **step** (`propose`) as the embedded folder name and the argument to
`guide`. Add the **skill name** (`gv-propose`) as the thing a harness sees. Folder names inside embedded `skills/` do
not change, so `SkillNames()` and the `guide` contract stay as they are.

```go
// SkillPrefix marks a skill as good-vibes'. Harnesses show and load this name.
const SkillPrefix = "gv-"

// SkillName is the harness-facing name of a step: "gv-" + step.
func SkillName(step string) string { return SkillPrefix + step }

// LegacyStubName is the old user-level stub name, "good-vibes-" + step. Install and remove clean it up.
func LegacyStubName(step string) string { return "good-vibes-" + step }
```

`StubName` goes away. A repo skill and its user-level stub both use `SkillName`, so there is one name per step. Each
embedded `SKILL.md` carries `name: gv-<step>`, and `SkillDescription` and `StubSkill` read from it unchanged.

```mermaid
flowchart TD
  EMB[embedded skills/step/SKILL.md<br/>name: gv-step] --> INIT[init: .agents/skills/gv-step]
  EMB --> GUIDE[guide step or gv-step]
  EMB --> STUB[skills install: gv-step stub]
  INIT -->|symlink| CL[.claude/skills/gv-step]
  HINT[hasRepoSkill step] -->|stat .agents/skills/SkillName step| INIT
  PROMPT[implement prompt] -->|names .agents/skills/gv-implement| INIT
```

Callers change as follows:

- `init.writeSkills` and `linkSkills` build paths with `SkillName(step)`.
- `cli.hasRepoSkill(dir, step)` and the guide's "this repo has its own skill" path use `SkillName(step)`.
- `implement.buildPrompt` names `.agents/skills/gv-implement/SKILL.md`. It already falls back to
  `good-vibes guide implement`.
- The `implement` skill body says "the `gv-close` skill".
- `guide` accepts either `propose` or `gv-propose` by trimming `SkillPrefix`. Agents see `/gv-propose` and will try that
  spelling; a failed lookup costs a turn for nothing.
- The stub body and `skills --help` text name `gv-<step>`.

### Migrating an old install

Migration is deterministic file work, with no judgment, so it lives in `init` and `skills install` and prompts nothing.

```mermaid
flowchart TD
  START[init or skills install] --> OLD{old step folder exists?}
  OLD -->|no| WRITE[write gv-step as today]
  OLD -->|yes| OWN{front matter name == step?}
  OWN -->|no, someone else's skill| KEEP[leave it, print left]
  OWN -->|yes| NEW{gv-step exists?}
  NEW -->|yes| WARN[leave both, print warning]
  NEW -->|no| MOVE[move folder, rewrite name: to gv-step]
  MOVE --> LINK[drop old .claude link, write new link]
  LINK --> WRITE
```

Rules:

1. **Repo skills.** For each step, if `.agents/skills/<step>/SKILL.md` has front matter `name: <step>` and
   `.agents/skills/gv-<step>` does not exist, move the folder and rewrite only the `name:` value. A hand-edited skill
   keeps its edits because it is moved, not regenerated. Then write the new embedded file only when missing, as `init`
   already does (`--force` overwrites).
2. **Harness links.** For each old `.claude/skills/<step>`: remove it when it is a symlink whose target is the old
   `.agents` folder, or a copied folder whose `SKILL.md` is byte-identical to the repo skill as it was before the
   `name:` rewrite. The link is compared by path, not followed, because the move leaves it dangling. Leave anything
   else and print `left`.
3. **User stubs.** `skills install` and `skills remove` also delete `good-vibes-<step>/SKILL.md` that carries
   `StubMarker`, then prune the empty folder. The new `gv-<step>` stub is written afterwards. An unmarked file stays.
4. **Idempotent.** A second run finds no old folder and prints only `skipped` lines.

Rejected options:

- **Rename the embedded folders to `gv-<step>`.** It makes `SkillNames()` return prefixed names and breaks
  `guide <step>`, which the proposal keeps unchanged.
- **Leave old folders and write new ones.** Two copies of one skill would show up in every harness, which is the clash
  the proposal set out to remove.
- **Aliases for the old names.** A PoC may break compatibility, and aliases would keep the generic names in the list.

## Verification

Run the standard Go test and lint commands. Beyond that, these scenarios must pass, each as a test in `internal/cli` or
`internal/templates`:

- A fresh `init --harness claude` writes `.agents/skills/gv-<step>/SKILL.md` for all five steps, with `name: gv-<step>`,
  and relative symlinks `.claude/skills/gv-<step>`. No bare `<step>` folder exists.
- A fixture repo laid out the old way (five `.agents/skills/<step>` folders and five symlinks) ends up with only the
  `gv-` folders and links after `init`. A hand-edited `propose` skill keeps its edit.
- A copied (non-symlink) old harness folder is removed only when byte-identical to the moved skill.
- A folder `.agents/skills/design` whose front matter names a different skill is left alone and reported.
- Old and new folders both present: nothing is deleted and the output warns.
- A second `init` changes nothing.
- `skills install --dir <tmp>` with a marked `good-vibes-propose` stub removes it and writes `gv-propose`. An unmarked
  `good-vibes-propose` file stays. `skills remove` removes both old and new marked stubs.
- `good-vibes guide propose` and `guide gv-propose` print the same text. `guide nope` lists valid steps unprefixed.
- The `propose` and `design` hints stay quiet when `.agents/skills/gv-propose` exists and show when it does not. They
  stay loud when only the old `.agents/skills/propose` exists, because nothing loads it any more.
- The embedded `agents.md` golden file and the stub golden text name the new skills.
- By hand, once: install the stub for Claude Code and OpenCode in a repo that also has `.agents/skills/gv-propose`, and
  confirm each harness lists one `gv-propose` and loads the repo copy (see Risks).

## Risks

- **Stub and repo skill now share a name.** The old `good-vibes-` prefix was chosen to keep a stub out of the way of a
  repo skill (`docs/guides/agent-access.md`). With one name, a harness that errors or double-lists on duplicates would
  regress the no-`init` path. Claude Code lets the project skill win. The manual check above covers OpenCode. If a
  harness double-lists, the fallback is a stub description that says "defers to the repo's gv-<step>", and we note the
  harness in the guide.
- **A moved folder with stale text.** A hand-edited skill survives the move but keeps old prose, for example a mention
  of the `close` skill. The `name:` rewrite is the only edit, so we print `moved` and tell the person to review it.
- **A wrong "own it" call.** Matching `name: <step>` could move someone's unrelated skill that happens to share a step's
  name and name field. That is a rename, not a delete, and the output lists every move. The cost is low.
- **Missed references.** Old names in prose would mislead agents. A repo-wide `rg` for the five bare skill names in
  backticks at the end of Phase 2 catches them; past changes under `changes/` and ADRs are history and stay as written.

## TODO

Effort: easy (one pattern applied across a known set of files; migration is plain file handling with clear rules)

### Phase 1: Name skills gv-<step> and migrate old installs

- [x] Add `SkillPrefix`, `SkillName`, and `LegacyStubName` in `internal/templates`, rename the five embedded skills'
      `name:` to `gv-<step>`, and use `SkillName` in `init` (repo folder and harness link), the stub name, the
      repo-skill hints, the guide's override path, `guide <step|gv-step>`, and the `implement` prompt and skill text;
      refresh the `agents.md` and stub goldens
- [x] Migrate old installs: move `.agents/skills/<step>` to `gv-<step>` with the `name:` rewrite, drop the matching old
      harness links, and have `skills install` and `skills remove` clean up marked `good-vibes-<step>` stubs, with
      fixture tests for each rule in Approach

### Phase 2: Dogfood and docs

- [x] Run `good-vibes init --harness claude` in this repo to move its own skills to `gv-<step>`
- [x] Docs: rewrite skill names in `README.md`, `AGENTS.md`, the embedded `agents.md`, `docs/guides/getting-started.md`,
      `docs/guides/agent-access.md` (including the stub-prefix explanation), `docs/guides/tickets.md`,
      `docs/concepts/change-lifecycle.md`, and `docs/reference/commands.md`; then `rg` for bare skill names to confirm
      none remain outside `changes/` and `docs/decisions/`

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
