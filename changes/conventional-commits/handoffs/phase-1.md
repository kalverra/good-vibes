# Phase 1: Phase 1: Recognise the header and the breaking footer

## Done

### Task 1: Add the `Header` model with `ParseHeader` and `String`, limited to the ten types, and make `normalizeSubject` normalize type case, treat an unknown prefix as prose, and cap only the description; remove `conventionalPrefixRe`.

- Added `internal/orchestrate/header.go` with `CommitType`, the ten type constants, `Header`, `ParseHeader`, and
  `String`. Parsing accepts `type(scope)!: description`, lowercases a known type, and leaves an unknown or malformed
  prefix as plain prose.
- Reworked `normalizeSubject` to parse the header, capitalize only untyped descriptions, and cap the description alone
  so the whole subject fits 72 runes. `conventionalPrefixRe` is gone.
- Added table tests for every type, uppercase types, scopes, `!`, prose fallbacks, and `String` round trips, plus a
  typed-subject capping case through `CommitPlans`.

### Task 2: Lift `BREAKING CHANGE:` paragraphs out of the body into a footer before the provenance trailers and set `!` on the header, deduped across phase and squash constituents.

- Pulled paragraphs that start with `BREAKING CHANGE:` or `BREAKING-CHANGE:` out of every task, final, close, phase, and
  squash body. Each one becomes a single canonical `BREAKING CHANGE:` line in the final block, directly above the
  provenance trailers.
- Set `!` on a typed subject whenever a footer is present and shortened the description again so the whole subject still
  fits 72 runes. A subject that already carries `!` stays marked, and an untyped subject keeps its prose.
- Deduped footers across phase and squash constituents, and carried a constituent's `!` up to the aggregate header.
- Left a token inside a fenced code block in the body, and left an empty `BREAKING CHANGE:` paragraph as prose.
- Added formatter tests for a typed task, an untyped task, duplicate spellings, subject recapping, a phase, a squash, and
  a fenced code block.

### Task 3: Add the type, scope, and breaking rule to `commitNoteGuidance`, `prompts/final-worker.md`, and `prompts/integration.md`, and update the commit section of `docs/concepts/orchestrated-runs.md`.

- Added the typed-subject rule to `commitNoteGuidance`, so task and phase-fix workers learn the ten types, optional
  scope, `!`, and the `BREAKING CHANGE:` paragraph.
- Added the same rule to the `## Commit note` blocks in `internal/orchestrate/prompts/final-worker.md` and
  `internal/orchestrate/prompts/integration.md`.
- Updated the commit section of `docs/concepts/orchestrated-runs.md` to describe the worker rule, recognized-header
  normalization, the description-only 72-rune cap, and the breaking-change footer sharing the trailer block.
- Added "the Conventional Commits header and breaking-footer rules" to the doc's budget reason and raised its line cap
  from 1332 to 1365.

## Deviations

### Task 3

- The design did not mention the docs budget. The commit section had one line of headroom, so describing typed headers
  and breaking footers needed a raised `max_lines` override. The reason names the new material.

## Open issues

### Task 1

- `Header.Breaking` is parsed but still unused by the formatter. A `!` survives only because `String` renders it;
  `BREAKING CHANGE:` paragraphs still become prose through `wrapBody` until the next task.
- `normalizeSubjectUnbounded` survives for the fallback truncation check in `fallbackSubject`. It now renders the parsed
  header plus the uncapped description.

### Task 2

- The footer shares git's final trailer block, as the design requires. `git interpret-trailers --parse` returns nothing
  for such a block because the token contains a space, so tools built on that command miss every trailer on a breaking
  commit. `provenance.Parse` still reads them because it scans every line.
- Phase and squash subjects are still untyped, so the `!` set there has no visible effect until phase 2 adds aggregate
  types.

### Task 3

- The rule is advisory. `CheckTaskNote` and note repair still accept any subject, so a run whose workers ignore the rule
  stays untyped at the aggregate step. Phase 2's aggregation therefore depends on workers choosing to type.
- The template markdown fixer wants `{{end}}` on the final bullet line. It is kept on its own line for readability;
  `rumdl check` passes with that layout as long as a blank line precedes it.

## Next-phase notes

### Task 1

- `ParseHeader` uses the exported constants, so phase 2 can reuse `CommitFeat`, `CommitFix`, and the rest for path and
  aggregate classification.
- `prefixRunes` is unexported but is the tool for keeping aggregated headers inside the cap in phase 2.
- Phase 2's close default subject still needs the `docs:` prefix; this task only changes normalization.

### Task 2

- Call `markBreaking(subject)` after setting an aggregate type. It sets `Breaking` and shortens the description so the
  header stays within the cap.
- `liftBreakingChanges(checkpoints)` returns cleaned copies plus the deduped footers. Reuse it for the squash aggregate
  when choosing types.
- `hasBreakingSubject(checkpoints)` reports whether any constituent already carries `!`.

### Task 3

- Phase 2 updates this same commit section again: path classification, aggregated phase and squash types, and the
  `docs: close <slug> into ADR` default all still need prose. The budget now has room for them.
- The doc still says the `close` commit uses `Close <slug> into ADR`; change it when the typed close default lands.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/orchestrate/commit.go`
- `internal/orchestrate/commit_test.go`
- `internal/orchestrate/header.go`
- `internal/orchestrate/header_test.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompts/final-worker.md`
- `internal/orchestrate/prompts/integration.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: gv-fix 500ms, lint 4.3s, markdown 0s, test 1m19.7s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
