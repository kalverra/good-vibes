# Task 2: Check the docs map against the diff before the handoff

## Done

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

- The design said the docs skill's step 1 becomes the map-and-diff search. Step 1 is the high-level docs read that
  `high-level-docs` added, so the search replaced step 2 instead. The design's approach bullet now says "its search
  step."
- The design said to drop the `sources` and `last_verified` front matter step. The step stays because front matter is
  still required; it now names only `summary`. Doc templates still emit `last_verified` until Phase 2, so a doc written
  from a template carries the key with no instruction to think about it. Phase 2 removes it from the templates.

## Open issues

- `docs/concepts/living-docs.md`, `docs/reference/doc-front-matter.md`, and the doc templates still describe and emit
  `sources`/`last_verified`, and `docs stale` still exists. The skills no longer mention them, so Phase 2 must land
  before those docs and the removal go out together.
- The `implement` step tells a session worker to diff against the commit the phase started from. An uncommitted phase
  has no such commit, so the worker falls back to the working-tree diff.

## Next-phase notes

- Phase 2 has no dependency on these edits. Search the skills again after removing `docs stale` to confirm no stale
  references survive.
- `.agents/skills/propose/SKILL.md` differs from its template in this repo; keep copying only the skills a task names.
