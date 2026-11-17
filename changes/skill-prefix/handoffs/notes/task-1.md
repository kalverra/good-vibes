# Task 1 notes

## Done

- Added `templates.SkillPrefix` (`"gv-"`), `templates.SkillName(step)`, and `templates.LegacyStubName(step)`; removed
  `templates.StubName`.
- Renamed the five embedded skills' front matter to `name: gv-<step>` and refreshed the skill and `agents.md` goldens.
- `init` writes and links `.agents/skills/gv-<step>` and `.claude/skills/gv-<step>`.
- `skills install` and `skills remove` use `gv-<step>` stubs; the stub body names `gv-<step>` and its help text says
  `gv-<step>`.
- `guide` accepts `gv-<step>` as well as `<step>`, names `.agents/skills/gv-<step>/SKILL.md` in the repo override, and
  the repo-skill hints stat the prefixed path. The implement prompt and skill name `gv-implement` and `gv-close`.

## Deviations

None.

## Open issues

- The root `AGENTS.md` managed block was updated to match the new template so `TestRootAgentsBlockMatchesTemplate`
  passes. The repo's own `.agents/skills/` folders and the `docs/` prose still use the old names until Phase 2.
- `templates.LegacyStubName` is added but not yet called; the next task uses it to clean up old stubs.
- `skills install` no longer touches an existing `good-vibes-<step>` stub, so old marked stubs stay until the migration
  task lands. The current tests use `gv-<step>` for the foreign-file cases.

## Next-phase notes

- Add migration in `init` and `skills install`/`skills remove` per the design: move only a `.agents/skills/<step>` whose
  front matter `name:` is that step, rewrite `name:` to `gv-<step>`, drop matching old `.claude` links, and remove marked
  `good-vibes-<step>` stubs with `LegacyStubName`.
- The migration fixture tests are not written yet.
