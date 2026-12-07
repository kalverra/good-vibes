# Phase 1 fix: Ship the built-in standards and extend the stack

## Done

- `config show --origin` now reads entries with `config.StringList`, which accepts both `[]string` and the
  TOML-decoded `[]any`, so a profile's `implement.profiles.<name>.review_context` prints its per-entry origins. Added a
  CLI test with a careful profile's `["@inherit", "x.md"]`.
- `review.ResolvePath` is now the one path rule: it trims, rejects an empty entry, expands `~` and `~\`, resolves other
  relative paths from the project root, and leaves absolute paths alone.
- `review.readBody` calls it, and `orchestrate.promptSource` calls it in place of `resolvePromptPath`. Deleted
  `internal/orchestrate/promptdata.go` and moved `TestResolvePromptPath`'s cases to `TestResolvePath` in `review_test.go`.

## Deviations

None.

## Open issues

- `review` now owns a path helper that `orchestrate` uses for prompt overrides too, so the dependency still runs
  `orchestrate` to `review`. `review` must not import `orchestrate`.
- `lens.go` has its own home expansion for lens guidance. It was outside this phase's review, but it is the same rule
  and a candidate for `review.ResolvePath` later.

## Next-phase notes

- Use `review.ResolvePath` for any new reviewer input path rather than writing another `~/` check.
- `config.StringList` is exported for callers that hold decoded `Values`; internal merge code uses the same function.

## Commit

refactor(review): share path resolution

Prompt overrides and review standards each carried their own `~/` and
project-root rule, and the two copies already disagreed on `~\` and empty
entries. One resolver in `review` removes the drift, and the CLI now prints
profile entry origins through the shared string-list reader.
