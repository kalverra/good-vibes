---
slug: repo-lenses
run: 20261123-195222-repo-lenses
outcome: done
generated: 2026-11-23T20:29:56Z
---

# Run summary: repo-lenses

## Outcome

- Status: done
- Branch: repo-lenses
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 32m44s
- Cost: $0.44
- Fresh input tokens: 510802
- Cache read tokens: 17949268
- Cache write tokens: 0
- Output tokens: 148918

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 18608988 | $0.44 |

## Phases

### Phase 1: Declare lenses and scaffold their sections

Tasks:

- [x] Add `[lenses.<name>]` to config with validation, add `internal/lens` with `Load` and `For`, and test both. Docs: add the `lenses` keys and a "Lenses" section to `docs/reference/config.md`, and a commented example to the embedded `config.toml` and its golden.
- [x] Render proposal-stage lenses in `propose` and design-stage lenses in `design` through `templates.Data.Lenses`, with golden tests for no lenses and two lenses. Docs: describe lens sections in `docs/reference/change-files.md`, add one line to the embedded `propose` and `design` skills telling the agent to fill every lens section from its comment, and add the "Lens" term to `GLOSSARY.md`.

Phase totals: 2 checkpoints, 12m17s, $0.18, 8978388 input / 55512 output / 8788926 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `[lenses.<name>]` to config with validation, add `internal/lens` with `Load` and `For`, and test both. Docs: add the `lenses` keys and a "Lenses" section to `docs/reference/config.md`, and a commented example to the embedded `config.toml` and its golden.

- Added `[lenses.<name>]` to config as `title`, `guidance`, and `stages`, with `stages` defaulting to all three and
  validation for the name, title, guidance, stage names, and built-in heading collisions.
- Added `internal/lens` with `Load`, which reads and sorts guidance files and drops front matter, and `For`, which
  filters lenses by stage.
- `Load` rejects a missing file, an empty body, and a body containing `-->`, and resolves project-relative, `~/`, and
  absolute guidance paths.
- Added tests for config loading, defaults, validation, loader errors, ordering, and stage filtering.
- Documented the keys and added a "Lenses" section in `docs/reference/config.md`, added a commented example to the
  starter `config.toml`, regenerated the key table, and added `lenses` to this repo's config-key vocabulary.

### Task 2: Render proposal-stage lenses in `propose` and design-stage lenses in `design` through `templates.Data.Lenses`, with golden tests for no lenses and two lenses. Docs: describe lens sections in `docs/reference/change-files.md`, add one line to the embedded `propose` and `design` skills telling the agent to fill every lens section from its comment, and add the "Lens" term to `GLOSSARY.md`.

- `templates.Data` gains `Lenses []templates.LensSection` (`Title`, `Guidance`), and the embedded `proposal.md` renders
  proposal lenses after `## Decision` while `design.md` renders design lenses after `## Risks` and before `## TODO`.
- `propose` and `design` load lenses with `lens.Load` from the project dir and pass the stage-filtered, name-ordered
  list, stopping before any write when the load fails.
- Added scaffold goldens in `internal/templates/testdata` for the proposal and design with no lenses and with two, and a
  CLI test proving each command gets only its stage's lenses in name order and that the lens sections leave the TODO
  grammar valid.
- Documented lens sections in `docs/reference/change-files.md`, added a fill-the-lens-sections line to the embedded
  `propose` and `design` skills, and added the "Lens" term to `GLOSSARY.md`.

### Phase 2: Enforce lens sections and keep them in the ADR

Tasks:

- [x] Add `lens` findings to `check` for missing or comment-only lens sections, gated by status, with one finding for a guidance file that fails to load. Docs: add the lens rule to `docs/concepts/change-lifecycle.md`.
- [x] Keep extra proposal sections in the ADR in `renderADR`, with tests for a proposal with and without one. Docs: note it in `docs/concepts/change-lifecycle.md` where the ADR's contents are listed.

Phase totals: 2 checkpoints, 7m55s, $0.09, 3121279 input / 30341 output / 3009658 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `lens` findings to `check` for missing or comment-only lens sections, gated by status, with one finding for a guidance file that fails to load. Docs: add the lens rule to `docs/concepts/change-lifecycle.md`.

- `check.LoadLenses` loads the configured lenses once per check run and turns a broken guidance file into one `lens`
  finding on `good-vibes.toml`; `check.All` and the single-change CLI path both use it.
- `check.Change` and `check.Changes` take the loaded lenses. A `proposed` change needs prose in every proposal-stage
  lens section, and an `accepted` or `designed` change needs it in every design-stage lens section.
- A missing section and a section holding only HTML comments are separate errors. A section with any prose, including
  `Not relevant: why`, passes. Later statuses are not checked.
- Tested each proposal and design status gate, comment-only and multi-line-comment sections, and the one-finding rule
  for a broken guidance file across two changes.
- Added the lens rule to `docs/concepts/change-lifecycle.md`.

### Task 4: Keep extra proposal sections in the ADR in `renderADR`, with tests for a proposal with and without one. Docs: note it in `docs/concepts/change-lifecycle.md` where the ADR's contents are listed.

- `renderADR` appends every proposal `##` section outside `ProposalSections`, in document order, after Decision and
  before the close-out sections, so a lens survives `done`.
- The `Goals` alias is skipped so it is not copied a second time next to `Goals and non-goals`.
- Tested a proposal with a `## Threat model` section: the ADR keeps it and the decision type's lint stays clean. Tested
  a proposal without one: the ADR holds only the standard sections, as before.
- Noted the extra-section copy in `docs/concepts/change-lifecycle.md` where the ADR's contents are listed.

### Phase 3: Give reviewers the lens guidance

Tasks:

- [x] Append review-stage lenses to the review context in `loadReviewPrompts`, update the override error to name lenses, and test the rendered task, handoff, and final prompts. Docs: add lenses to "Reviewer standards and prompts" in `docs/reference/config.md` and to `docs/concepts/orchestrated-runs.md`.
- [x] Amend `ARCHITECTURE.md`: add a "Lenses" subsection under "Cross-cutting concerns" with a diagram of one lens feeding the scaffold, `check`, and reviewers, and add `lens` to the "Storage and read models" code map.

Phase totals: 3 checkpoints, 11m6s, $0.15, 5841237 input / 54602 output / 5665638 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Append review-stage lenses to the review context in `loadReviewPrompts`, update the override error to name lenses, and test the rendered task, handoff, and final prompts. Docs: add lenses to "Reviewer standards and prompts" in `docs/reference/config.md` and to `docs/concepts/orchestrated-runs.md`.

- `loadReviewPrompts` now loads lenses once, keeps the `review` stage, and appends each as a `### Lens: <title>` block
  with the "Judge the change against this lens" line and its guidance after the `review_context` files.
- The override guard still fires when `.Context` is missing, and its error now names what feeds the context:
  `implement.review_context`, the review lenses, or both.
- A broken guidance file stops the run at start with the `lens "<name>"` error.
- Tests render the task, handoff, and final reviewer prompts with a review lens, prove a design-only lens stays out and
  lens guidance follows the context files, and cover the error for each of the three templates with lenses alone.
- Docs: added review-stage lenses to "Reviewer standards and prompts" in `docs/reference/config.md` and to the reviewer
  prompt and final-gate passages in `docs/concepts/orchestrated-runs.md`.

### Task 6: Amend `ARCHITECTURE.md`: add a "Lenses" subsection under "Cross-cutting concerns" with a diagram of one lens feeding the scaffold, `check`, and reviewers, and add `lens` to the "Storage and read models" code map.

- Added a "Lenses" subsection under "Cross-cutting concerns" in `ARCHITECTURE.md` with a diagram of one lens feeding the
  scaffold, `check`, and the reviewer, handoff-reviewer, and final-reviewer prompts.
- Added `lens` to the "Storage and read models" code map, showing `config` feeding `lens` and `lens` feeding `cli` and
  `orchestrate`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/guides/agent-access.md — still true: the `Next:` hint and stub flow are unchanged, and the new skill line only asks the agent to fill lens sections. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: hooks still run `check`, and a `lens` finding is one more check result. (claude@claude-sonnet-5-5)
- docs/reference/commands.md — updated
