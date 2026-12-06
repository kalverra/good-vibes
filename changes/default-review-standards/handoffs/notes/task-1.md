# Task 1: Ship the built-in standards

## Done

- Added `internal/review` with `Source`, `Stack`, `Builtin`, `Load`, and `Stable`. `@default` resolves to the embedded
  standards, configured paths read from the project root or `~/`, front matter is dropped, and empty bodies are skipped.
- Embedded `internal/templates/files/review/standards.md`, adapted from the coding-standards skill body with the
  `REVIEW.md` precedence line on top; added `templates.File` and `TemplateReviewStandards` to read it without rendering.
- Changed the default `implement.review_context` to `["@default"]` and built `prompts.context` from `stack.Stable()` plus
  review-stage lenses in place of `loadReviewContext`. Old runs that saved no list keep reviewing without standards.
- Updated the reviewer prompt tests (task, phase, handoff, and final system text), the config defaults test, and the
  policy tests for the new default.
- Rewrote the "Reviewer standards and prompts" prose, the "Reviewer prompts" concept section, the Lenses architecture
  diagram, and added **Review standards** to the glossary, then regenerated the config reference.

## Deviations

- No prompt golden files exist in the repo; the prompt template tests are the rendered-text contract, so they were
  updated and extended instead. The summary and round-trace goldens never held reviewer prompt text.
- `review.Load` takes only `projectDir` and `entries` in this phase. Phase 2 adds the per-entry origins, repo, and
  revision parameters when it starts reading `REVIEW.md` files from the base.
- `Source.Origin` is `"embedded"` for the built-in and `"config"` for configured files until phase 2 supplies each
  entry's real origin.

## Open issues

- `converge-review-loop` has already landed in this worktree: the final reviewer's standards live in its non-configurable
  system template, so a custom final turn template still loads without `.Context`.
- The default now sets standards on every fresh install, so a custom `reviewer` or `handoff_reviewer` template that
  omits `.Context` fails at start. Two run tests that used such templates were updated to render `.Context`.
- A resumed run saved before this change has a nil `ReviewContext`; it keeps reviewing without standards, which matches
  the old behavior until the run restarts.

## Next-phase notes

- Phase 2 should widen `review.Load` to accept `origins []string`, the `*gitx.Repo`, and the base revision, then add
  `Root`, `Scoped(paths)`, and the `rules.md` packet output. `Stable()` already appends `Root` when set.
- The `@default` guard in `review.Load` errors on any other `@` entry; phase 2's merge-time validation should own the
  `@inherit` and unknown-entry errors with the layer name, leaving this as a backstop.
- `docs/concepts/orchestrated-runs.md` is at the 250-line concept budget; phase 2 should move any added `REVIEW.md`
  mechanics to the config reference or replace prose rather than grow the section.

## Commit

feat(review): ship built-in review standards

Every reviewer now applies a coding-standards document shipped in the binary instead of nothing on a fresh install.
Config can replace it with its own files or keep it beside them with `@default`.
