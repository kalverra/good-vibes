# Task 1: Header model and typed subject normalization

## Done

- Added `internal/orchestrate/header.go` with `CommitType`, the ten type constants, `Header`, `ParseHeader`, and
  `String`. Parsing accepts `type(scope)!: description`, lowercases a known type, and leaves an unknown or malformed
  prefix as plain prose.
- Reworked `normalizeSubject` to parse the header, capitalize only untyped descriptions, and cap the description alone
  so the whole subject fits 72 runes. `conventionalPrefixRe` is gone.
- Added table tests for every type, uppercase types, scopes, `!`, prose fallbacks, and `String` round trips, plus a
  typed-subject capping case through `CommitPlans`.

## Deviations

None.

## Open issues

- `Header.Breaking` is parsed but still unused by the formatter. A `!` survives only because `String` renders it;
  `BREAKING CHANGE:` paragraphs still become prose through `wrapBody` until the next task.
- `normalizeSubjectUnbounded` survives for the fallback truncation check in `fallbackSubject`. It now renders the parsed
  header plus the uncapped description.

## Next-phase notes

- `ParseHeader` uses the exported constants, so phase 2 can reuse `CommitFeat`, `CommitFix`, and the rest for path and
  aggregate classification.
- `prefixRunes` is unexported but is the tool for keeping aggregated headers inside the cap in phase 2.
- Phase 2's close default subject still needs the `docs:` prefix; this task only changes normalization.

## Commit

Add a parsed commit header and type-aware subjects

Subjects were matched by a loose regex, so any lowercase prefix passed and a
typo like wip: shipped as a type. Parsing against the ten known types keeps a
real header intact and lets later phases tag commits by their diff.
