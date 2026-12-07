# Phase 1: Phase 1: Ship the built-in standards and extend the stack

## Done

### Task 1: Ship the built-in standards: add `internal/review` with `Source`, `Stack`, `Builtin`…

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

### Task 2: Extend instead of replace: resolve `@inherit` in `config.merge` for…

- `config.merge` expands `@inherit` in `implement.review_context` against the list the layers below resolved, so a user
  config can extend the built-in standards and a project file can extend the user list. A list without `@inherit` still
  replaces the layer below, and `[]` still turns the standards off.
- `@inherit` with no lower list, an unknown `@` entry, an empty entry, and a repeated entry fail at merge time with the
  layer and key named. Profile lists are validated the same way and keep their `@inherit` token until they overlay the
  plain list.
- `Loaded` gained `ListOrigins`, one origin per resolved entry, and `config show --origin` prints an indented line for
  each entry under the list key.
- Updated the `implement.review_context` key comment and the "Reviewer standards and prompts" prose in
  `internal/config/defaults.toml`, then regenerated `docs/reference/config.md`.
- Added config tests for replace, extend, empty-list inheritance, off, profile inheritance, unknown entries, and
  repeats, a merge test for `@inherit` with nothing below, and a CLI test for the per-entry origins.

### Phase review fix

- `config show --origin` now reads entries with `config.StringList`, which accepts both `[]string` and the
  TOML-decoded `[]any`, so a profile's `implement.profiles.<name>.review_context` prints its per-entry origins. Added a
  CLI test with a careful profile's `["@inherit", "x.md"]`.
- `review.ResolvePath` is now the one path rule: it trims, rejects an empty entry, expands `~` and `~\`, resolves other
  relative paths from the project root, and leaves absolute paths alone.
- `review.readBody` calls it, and `orchestrate.promptSource` calls it in place of `resolvePromptPath`. Deleted
  `internal/orchestrate/promptdata.go` and moved `TestResolvePromptPath`'s cases to `TestResolvePath` in `review_test.go`.

## Deviations

### Task 1

- No prompt golden files exist in the repo; the prompt template tests are the rendered-text contract, so they were
  updated and extended instead. The summary and round-trace goldens never held reviewer prompt text.
- `review.Load` takes only `projectDir` and `entries` in this phase. Phase 2 adds the per-entry origins, repo, and
  revision parameters when it starts reading `REVIEW.md` files from the base.
- `Source.Origin` is `"embedded"` for the built-in and `"config"` for configured files until phase 2 supplies each
  entry's real origin.

### Task 2

- A profile's `@inherit` is expanded when the profile overlays the plain list, not during the base merge. This keeps
  the design's rule that it resolves against the plain `implement.review_context` and lets it see a plain value set in
  the same or a higher file. The plain key still resolves each layer's `@inherit` against the accumulated list.
- Rewrapped one paragraph in `internal/orchestrate/doc.go` so the generated `docs/reference/run-state.md` matches
  rumdl's line-length normalization. Without it, `docs generate --check` and `rumdl` undo each other; the text is
  unchanged.

## Open issues

### Task 1

- `converge-review-loop` has already landed in this worktree: the final reviewer's standards live in its non-configurable
  system template, so a custom final turn template still loads without `.Context`.
- The default now sets standards on every fresh install, so a custom `reviewer` or `handoff_reviewer` template that
  omits `.Context` fails at start. Two run tests that used such templates were updated to render `.Context`.
- A resumed run saved before this change has a nil `ReviewContext`; it keeps reviewing without standards, which matches
  the old behavior until the run restarts.

### Task 2

- Phase 2 still widens `review.Load` with per-entry origins, a repo, and a base revision. The resolved list keeps
  `@default` as a token, and profile entries keep `@inherit` in `Config.Implement.Profiles`; both are intentional.
- `config show --origin` prints per-entry lines for every tracked list, not only `implement.review_context`. The list's
  summary line still reports the layer that last set the key.
- This repo's user config names the coding-standards skill file, which replaces the default, so this repo keeps today's
  standard text rather than `@default`.

### Phase review fix

- `review` now owns a path helper that `orchestrate` uses for prompt overrides too, so the dependency still runs
  `orchestrate` to `review`. `review` must not import `orchestrate`.
- `lens.go` has its own home expansion for lens guidance. It was outside this phase's review, but it is the same rule
  and a candidate for `review.ResolvePath` later.

## Next-phase notes

### Task 1

- Phase 2 should widen `review.Load` to accept `origins []string`, the `*gitx.Repo`, and the base revision, then add
  `Root`, `Scoped(paths)`, and the `rules.md` packet output. `Stable()` already appends `Root` when set.
- The `@default` guard in `review.Load` errors on any other `@` entry; phase 2's merge-time validation should own the
  `@inherit` and unknown-entry errors with the layer name, leaving this as a backstop.
- `docs/concepts/orchestrated-runs.md` is at the 250-line concept budget; phase 2 should move any added `REVIEW.md`
  mechanics to the config reference or replace prose rather than grow the section.

### Task 2

- Read standards from `cfg.Implement.ReviewContext`; it is already resolved and never contains `@inherit`.
- `Loaded.ListOrigins` is available for phase 3's command if it needs each entry's layer, but `review.Load` still owns
  file resolution and will need its own origin handling when it gains the base revision.

### Phase review fix

- Use `review.ResolvePath` for any new reviewer input path rather than writing another `~/` check.
- `config.StringList` is exported for callers that hold decoded `Values`; internal merge code uses the same function.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/orchestration/cache-friendly-prompts.md`
- `docs/decisions/tui/tui-redesign.md`
- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `internal/cli/cli_test.go`
- `internal/cli/config.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/config/merge_test.go`
- `internal/orchestrate/doc.go`
- `internal/orchestrate/policy_test.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/promptdata.go`
- `internal/orchestrate/promptdata_test.go`
- `internal/orchestrate/run_test.go`
- `internal/review/review.go`
- `internal/review/review_test.go`
- `internal/templates/files/review/standards.md`
- `internal/templates/templates.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2, phase-1-review-1, phase-1-review-2
- Verify: verify passed: gv-fix reused, lint 5s, markdown reused, test 1m2.2s, test-runs 3m36.8s, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 2 of 2; verify failures: 1
