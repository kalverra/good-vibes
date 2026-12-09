# Phase 2: Phase 2: Teach the keep test

## Done

### Task 3: Put the keep sentence in the `AGENTS.md` block template and the design, implement, and…

- Put the keep sentence in the embedded `AGENTS.md` block and in the design, implement, and docs skills.
- Added the sentence and the default 60-word cap to the docs skill's `GLOSSARY.md` rule and step 6, and to the glossary
  template's guidance comment.
- Rewrote docs-prune step 8 to read `entries-unused`, `entries-length`, and `prose` findings on high-level docs and
  draft an amending proposal from the finding counts instead of editing the doc.
- Ran `good-vibes update`, which refreshed the repo's `AGENTS.md` block and the four changed `.agents/skills/gv-*`
  copies; `.claude/skills` follows by symlink. `good-vibes check` reports no differing or missing managed copy.
- Updated `TestDocsAndDocsPruneSkills` to assert the keep sentence and the 60-word cap instead of the removed
  "internal helper or struct names" phrase.

## Deviations

### Task 3

- The design's keep-test paragraph said update refreshes a `CLAUDE.md` copy. This repo has no `CLAUDE.md`; plain
  `good-vibes update` refreshed `.agents/skills` and the `AGENTS.md` block, and the `.claude/skills` symlinks already
  point at the repo skills. Corrected that sentence in the design.
- The keep sentence wraps across lines after Markdown reflow, so verifying it takes `rg -U` rather than a single-line
  match.

## Open issues

### Task 3

- `good-vibes docs lint --all` still reports 11 `entries-unused` warnings for Phase 3: `Unfilled section`,
  `Upgrade notice`, `Doc budget`, `Doc verdict`, `Derived file`, `Fence check`, `Base sync`, `Suggested cadence`,
  `Reviews checklist`, `Hosted dashboard`, `Resume plan`. The two pre-existing warnings from Task 1 remain.
- No skill or `AGENTS.md` managed copy differs from the binary after the update.

## Next-phase notes

### Task 3

- Phase 3 should name `Unfilled section` where `docs/concepts/change-lifecycle.md` explains the `unfilled` error and
  `Upgrade notice` in `docs/guides/install.md`'s Upgrade section, then find a home for the other nine. Leave
  `GLOSSARY.md` untouched.
- Phase 3 must not edit `GLOSSARY.md`; an unused term with no reader goes in that phase's handoff.
- Future edits to these embedded skills or the `AGENTS.md` template need `good-vibes update` so the repo copies stay
  current.

## Files touched

- `.agents/skills/gv-design/SKILL.md`
- `.agents/skills/gv-docs-prune/SKILL.md`
- `.agents/skills/gv-docs/SKILL.md`
- `.agents/skills/gv-implement/SKILL.md`
- `AGENTS.md`
- `internal/templates/files/agents.md`
- `internal/templates/files/glossary.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/docs-prune/SKILL.md`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/files/skills/implement/SKILL.md`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: gv-fix 300ms, lint 2s, markdown 100ms, test 32.5s, tidy 0s, docs 400ms; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
