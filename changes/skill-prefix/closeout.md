---
draft: true
---

# Close-out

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
  link is compared by path rather than followed, and a copied folder is compared against the skill bytes from before
  the `name:` rewrite.
- Migration writes the new `.claude/skills/gv-<step>` link itself, even without `--harness`, so a repo with old links
  keeps a working one. `linkSkills` then reports that same link as `skipped ... (exists)` in the same run. The result is
  right; the output reads oddly.
- `init` still writes the embedded skill only when the file is missing, and `--force` overwrites. A moved skill keeps
  stale prose until someone edits it, which is why the `moved` line says to check its text. Do not use `init --force` to
  refresh a repo's skills.
- Ownership comes from `name: <step>`. A foreign skill that happens to use a step's name as its skill name is moved,
  not deleted, and every move is printed. When both names exist, `init` warns and deletes nothing.
- An unmarked `good-vibes-<step>` stub stays. Only marked stubs are removed, and `install` and `remove` still reject
  foreign files without `--force`.
- The docs sweep found old names outside the design's file list: `GLOSSARY.md`, which required the proposal's
  `amends: [glossary]`, plus `docs/reference/config.md`, `docs/reference/change-files.md`, and
  `docs/concepts/orchestrated-runs.md`. Leaving them would send agents to folders that no longer exist.

## Follow-ups

- Run the design's manual harness check: install the `gv-propose` stub beside `.agents/skills/gv-propose` in a scratch
  repo, then confirm Claude Code and OpenCode each list one `gv-propose` and load the repo copy. If a harness
  double-lists, make the stub description defer to the repo skill and name the harness in
  `docs/guides/agent-access.md`.
- Regenerate `docs/llms.txt` and `docs/decisions/llms.txt`. Both were stale at `HEAD` and still describe the propose and
  design skills by their old names, so `good-vibes check` warns once per map. Regeneration rewrites the decision
  section of the main map, so give it its own change.
- Fix `docs/guides/agent-access.md`, which says "the step is `gv-propose` in both places". The step is still `propose`;
  `gv-propose` is the skill name, and the proposal's non-goals keep the two apart.
- Refresh the repo's own `.agents/skills/gv-propose/SKILL.md` by hand to add the `depends_on` paragraph from the
  embedded template. The copy predates that paragraph, and `init --force` would discard the repo's other hand edits.
- Consider making `linkSkills` stay quiet about a link the migration just wrote, so one `init` run does not print both
  `moved` and `skipped (exists)` for the same step.
