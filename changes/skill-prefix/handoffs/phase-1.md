# Phase 1: Phase 1: Name skills gv-<step> and migrate old installs

## Done

### Task 1: Add `SkillPrefix`, `SkillName`, and `LegacyStubName` in `internal/templates`, rename the five embedded skills' `name:` to `gv-<step>`, and use `SkillName` in `init` (repo folder and harness link), the stub name, the repo-skill hints, the guide's override path, `guide <step|gv-step>`, and the `implement` prompt and skill text; refresh the `agents.md` and stub goldens

- Added `templates.SkillPrefix` (`"gv-"`), `templates.SkillName(step)`, and `templates.LegacyStubName(step)`; removed
  `templates.StubName`.
- Renamed the five embedded skills' front matter to `name: gv-<step>` and refreshed the skill and `agents.md` goldens.
- `init` writes and links `.agents/skills/gv-<step>` and `.claude/skills/gv-<step>`.
- `skills install` and `skills remove` use `gv-<step>` stubs; the stub body names `gv-<step>` and its help text says
  `gv-<step>`.
- `guide` accepts `gv-<step>` as well as `<step>`, names `.agents/skills/gv-<step>/SKILL.md` in the repo override, and
  the repo-skill hints stat the prefixed path. The implement prompt and skill name `gv-implement` and `gv-close`.

### Task 2: Migrate old installs: move `.agents/skills/<step>` to `gv-<step>` with the `name:` rewrite, drop the matching old harness links, and have `skills install` and `skills remove` clean up marked `good-vibes-<step>` stubs, with fixture tests for each rule in Approach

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

### Task 1

- The root `AGENTS.md` managed block was updated to match the new template so `TestRootAgentsBlockMatchesTemplate`
  passes. The repo's own `.agents/skills/` folders and the `docs/` prose still use the old names until Phase 2.
- `templates.LegacyStubName` is added but not yet called; the next task uses it to clean up old stubs.
- `skills install` no longer touches an existing `good-vibes-<step>` stub, so old marked stubs stay until the migration
  task lands. The current tests use `gv-<step>` for the foreign-file cases.

### Task 2

- Migration creates the new harness link for a step it moved even without `--harness`, so a repo that had old Claude
  links keeps one working link instead of a dangling one. `linkSkills` still prints `skipped ... (exists)` for it on
  the same run.
- `docs/guides/agent-access.md` and `docs/reference/commands.md` still describe `good-vibes-<step>` stubs. Phase 2
  rewrites them.
- The repo's own `.agents/skills/` folders still use the old names until the Phase 2 `init` run.

## Next-phase notes

### Task 1

- Add migration in `init` and `skills install`/`skills remove` per the design: move only a `.agents/skills/<step>` whose
  front matter `name:` is that step, rewrite `name:` to `gv-<step>`, drop matching old `.claude` links, and remove marked
  `good-vibes-<step>` stubs with `LegacyStubName`.
- The migration fixture tests are not written yet.

### Task 2

- Run `good-vibes init --harness claude` in the repo to move its own five skills; the old folders should print `moved`
  once and never again.
- When rewriting `docs/guides/agent-access.md`, say that `gv-<step>` is both the repo skill and the stub name, that
  install/remove clean up marked `good-vibes-<step>` stubs, and that an unmarked old stub stays.

## Files touched

- `AGENTS.md`
- `internal/cli/cli_test.go`
- `internal/cli/guide.go`
- `internal/cli/guide_test.go`
- `internal/cli/hints_test.go`
- `internal/cli/init.go`
- `internal/cli/migrate.go`
- `internal/cli/migrate_test.go`
- `internal/cli/skills.go`
- `internal/cli/skills_test.go`
- `internal/implement/prompt.go`
- `internal/templates/files/agents.md`
- `internal/templates/files/skills/close/SKILL.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/files/skills/implement/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/templates/templates.go`
- `internal/templates/templates_test.go`
- `internal/templates/testdata/golden/agents.md`
- `internal/templates/testdata/golden/skills/close/SKILL.md`
- `internal/templates/testdata/golden/skills/design/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/implement/SKILL.md`
- `internal/templates/testdata/golden/skills/propose/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 3.1s, test 50.4s, docs 1.1s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
