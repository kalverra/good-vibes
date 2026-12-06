# Task 2: Extend instead of replace

## Done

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

## Deviations

- A profile's `@inherit` is expanded when the profile overlays the plain list, not during the base merge. This keeps
  the design's rule that it resolves against the plain `implement.review_context` and lets it see a plain value set in
  the same or a higher file. The plain key still resolves each layer's `@inherit` against the accumulated list.
- Rewrapped one paragraph in `internal/orchestrate/doc.go` so the generated `docs/reference/run-state.md` matches
  rumdl's line-length normalization. Without it, `docs generate --check` and `rumdl` undo each other; the text is
  unchanged.

## Open issues

- Phase 2 still widens `review.Load` with per-entry origins, a repo, and a base revision. The resolved list keeps
  `@default` as a token, and profile entries keep `@inherit` in `Config.Implement.Profiles`; both are intentional.
- `config show --origin` prints per-entry lines for every tracked list, not only `implement.review_context`. The list's
  summary line still reports the layer that last set the key.
- This repo's user config names the coding-standards skill file, which replaces the default, so this repo keeps today's
  standard text rather than `@default`.

## Next-phase notes

- Read standards from `cfg.Implement.ReviewContext`; it is already resolved and never contains `@inherit`.
- `Loaded.ListOrigins` is available for phase 3's command if it needs each entry's layer, but `review.Load` still owns
  file resolution and will need its own origin handling when it gains the base revision.

## Commit

feat(config): extend review_context with @inherit

Users can now add standards from a higher config layer without retyping the
list below. `config show --origin` shows where each entry came from, so a
project can extend the built-in standards or a user list without guessing.
