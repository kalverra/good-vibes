# Task 1: Give final reviewers the docs map

## Done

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

## Deviations

- No `Worktree.DiffNamesSince`. `gitx.Worktree.ChangedSince` already returns the staged paths since a base, and
  `high-level-docs` landed first with that name. Adding a second method with identical behavior would duplicate it, so
  `finalDocs` reuses `ChangedSince`. The design's approach section now says so; the task wording was left alone.

## Open issues

- The default `## Docs` section appears only on a fresh reviewer conversation, because it is gated on `DocsMap`. A
  resumed turn still gets the whole diff and `.TouchedDocs` is passed on every turn, so a custom template can render the
  touched list without the map. If the default needs it every round, split the section condition.
- The touched list includes any changed path under the docs root, including a regenerated `docs/llms.txt`. Reviewers are
  told to judge docs by their summary, so the generated index is noise at worst.

## Next-phase notes

- Phase 2 removes `Scan.Stale`, `LastChangeFunc`, `check.Options.LastChange`, `gitx.Repo.LastChangeDate`, the
  `docs stale` command, and the source-glob lint. Nothing added here depends on any of them.
- `touchedDocs` is the only diff-to-docs filter in the orchestrate package. Reuse it if another gate needs the same
  list.
