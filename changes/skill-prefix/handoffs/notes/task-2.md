# Task 2 notes

## Done

- Added `internal/cli/migrate.go`. `init` now moves a `.agents/skills/<step>` folder whose front matter `name:` is
  that step to `.agents/skills/gv-<step>`, rewrites only the `name:` line, and keeps the rest of the file and any
  extra files in the folder. A folder with a different `name:` is left and printed as `left`; when both names exist it
  prints a `warning` and deletes nothing.
- The migration drops the old `.claude/skills/<step>` entry when it is a symlink to the moved folder or a copied
  folder whose `SKILL.md` matches the pre-rewrite skill bytes, then writes the matching `gv-<step>` link. Any other
  entry is left and printed as `left`.
- `skills install` and `skills remove` remove a marked `good-vibes-<step>/SKILL.md` and prune its folder before
  touching the `gv-<step>` stub. An unmarked old stub stays and prints `skipped`. Both help texts mention the cleanup.
- Added `internal/cli/migrate_test.go` with fixture tests for the move with a hand edit, identical vs. differing
  copies, a foreign repo skill, both names present, a second run, and install/remove stub cleanup.
- Corrected the design's harness-link rule: the symlink is compared by path because the move leaves it dangling, and
  copies are compared to the pre-rewrite bytes.

## Deviations

None.

## Open issues

- Migration creates the new harness link for a step it moved even without `--harness`, so a repo that had old Claude
  links keeps one working link instead of a dangling one. `linkSkills` still prints `skipped ... (exists)` for it on
  the same run.
- `docs/guides/agent-access.md` and `docs/reference/commands.md` still describe `good-vibes-<step>` stubs. Phase 2
  rewrites them.
- The repo's own `.agents/skills/` folders still use the old names until the Phase 2 `init` run.

## Next-phase notes

- Run `good-vibes init --harness claude` in the repo to move its own five skills; the old folders should print `moved`
  once and never again.
- When rewriting `docs/guides/agent-access.md`, say that `gv-<step>` is both the repo skill and the stub name, that
  install/remove clean up marked `good-vibes-<step>` stubs, and that an unmarked old stub stays.
