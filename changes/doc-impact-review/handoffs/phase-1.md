# Phase 1: Phase 1: Give final reviewers the docs map

## Done

### Task 1: Add `Worktree.DiffNamesSince`, add `DocsMap` and `TouchedDocs` to the final reviewer prompt data, render the `## Docs` section and the `[Docs]` category in the default template, and degrade cleanly on a scan error; update `docs/concepts/orchestrated-runs.md` and the final reviewer prompt key in `docs/reference/config.md`

- `lane.finalDocs` in `internal/orchestrate/final.go` builds the docs map from a fresh worktree scan and the docs paths
  the run diff touches (docs root plus configured high-level docs). A scan error reports `docs map unavailable` and
  drops the section instead of stopping the run.
- `finalReviewerPrompt` gained `DocsMap` and `TouchedDocs`, with a `TouchedDocList` helper. `DocsMap` goes only to a
  fresh reviewer session, like the other static documents; `TouchedDocs` travels on every turn.
- The default `final-reviewer.md` renders `## Docs` after the diff, tells reviewers to check docs whose summaries cover
  changed behavior, and ranks `[Docs]` between Tests and Performance.
- Tests cover a fresh prompt with map and touched list, a resumed fix round without the section, a failed scan that
  still reviews, and the template's docs section.
- `docs/concepts/orchestrated-runs.md` describes the final reviewer's docs context in the final-gate and reviewer-prompt
  sections and adds Docs to the verdict ranking. `docs/reference/config.md` names the new fields on the
  `implement.prompts.final_reviewer` key and in the prompt prose.

### Task 2: Update the `implement` and `docs` skills in `internal/templates/files/skills` and `.agents/skills` to check the docs map against the diff before the handoff

- The `implement` skill gained a step before the handoff: read `docs/llms.txt`, list the phase's changed paths, and fix
  every doc whose summary covers behavior the phase made wrong. The handoff, check, and close steps moved down one.
- The `docs` skill finds invalidated docs from the docs map and the diff instead of `good-vibes docs list` plus `rg`,
  and its front matter step names only `summary`.
- The `docs` skill dropped the `sources`/`last_verified` guidance and the `docs stale` rule, replaced by a rule that a
  doc whose summary covers changed behavior belongs in the same change even when no task names it.
- Both copies changed: `internal/templates/files/skills/{implement,docs}/SKILL.md` and
  `.agents/skills/{implement,docs}/` are identical, and the golden snapshots under
  `internal/templates/testdata/golden/skills/` were regenerated.

## Deviations

### Task 1

- No `Worktree.DiffNamesSince`. `gitx.Worktree.ChangedSince` already returns the staged paths since a base, and
  `high-level-docs` landed first with that name. Adding a second method with identical behavior would duplicate it, so
  `finalDocs` reuses `ChangedSince`. The design's approach section now says so; the task wording was left alone.

### Task 2

- The design said the docs skill's step 1 becomes the map-and-diff search. Step 1 is the high-level docs read that
  `high-level-docs` added, so the search replaced step 2 instead. The design's approach bullet now says "its search
  step."
- The design said to drop the `sources` and `last_verified` front matter step. The step stays because front matter is
  still required; it now names only `summary`. Doc templates still emit `last_verified` until Phase 2, so a doc written
  from a template carries the key with no instruction to think about it. Phase 2 removes it from the templates.

## Open issues

### Task 1

- The default `## Docs` section appears only on a fresh reviewer conversation, because it is gated on `DocsMap`. A
  resumed turn still gets the whole diff and `.TouchedDocs` is passed on every turn, so a custom template can render the
  touched list without the map. If the default needs it every round, split the section condition.
- The touched list includes any changed path under the docs root, including a regenerated `docs/llms.txt`. Reviewers are
  told to judge docs by their summary, so the generated index is noise at worst.

### Task 2

- `docs/concepts/living-docs.md`, `docs/reference/doc-front-matter.md`, and the doc templates still describe and emit
  `sources`/`last_verified`, and `docs stale` still exists. The skills no longer mention them, so Phase 2 must land
  before those docs and the removal go out together.
- The `implement` step tells a session worker to diff against the commit the phase started from. An uncommitted phase
  has no such commit, so the worker falls back to the working-tree diff.

## Next-phase notes

### Task 1

- Phase 2 removes `Scan.Stale`, `LastChangeFunc`, `check.Options.LastChange`, `gitx.Repo.LastChangeDate`, the
  `docs stale` command, and the source-glob lint. Nothing added here depends on any of them.
- `touchedDocs` is the only diff-to-docs filter in the orchestrate package. Reuse it if another gate needs the same
  list.

### Task 2

- Phase 2 has no dependency on these edits. Search the skills again after removing `docs stale` to confirm no stale
  references survive.
- `.agents/skills/propose/SKILL.md` differs from its template in this repo; keep copying only the skills a task names.

## Files touched

- `.agents/skills/docs/SKILL.md`
- `.agents/skills/implement/SKILL.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/orchestrate/final.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/run_test.go`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/files/skills/implement/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/implement/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: test 1m5.9s, docs 400ms; skipped: lint (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
