# Phase 2: Phase 2: Read trailers in history lookups

## Done

### Task 3: Make `DecisionSlugsForPaths` read commit bodies and add slugs from `provenance.Parse` (changes and ADR file stems), and make `AddHistoryMatches` resolve a slug by file stem, then by `adr-<slug>` id. Cover per-task, per-phase, squash-merged, and moved-ADR fixture repos, and update the `docs for` entry in `docs/reference/commands.md`.

- `DecisionSlugsForPaths` now reads each commit's body and adds change slugs from `provenance.Parse`, plus the file
  stem of every parsed `ADR` path, alongside the same-commit ADR and subject matches.
- `commitsForPaths` reads `%H%x00%s%x00%B%x1e`, so records keep a body without splitting on blank lines.
- `AddHistoryMatches` resolves a slug by ADR file stem first, then by the ADR's `adr-<slug>` id, and passes both kinds
  of slug to the history callback so a moved ADR still matches a subject.
- Fixture tests cover per-task, per-phase, squash-merged, moved-ADR, and prose bodies in `gitx`; `docs` tests pin the
  moved-ADR id fallback and the stem-first order; a `cli` test runs `docs for --git` on a moved ADR.
- The `docs for` entry in `docs/reference/commands.md` explains body trailers and slug resolution. Two nearby
  paragraphs were trimmed to keep the reference doc inside its line budget.

## Deviations

None.

## Open issues

### Task 3

- `DecisionSlugsForPaths` still returns any parsed slug, including one that names no ADR. `AddHistoryMatches` drops the
  unknown ones, so callers that use the raw list must filter.
- A body `ADR` value yields only its base file stem. A path that is not `.md` is ignored.

## Next-phase notes

### Task 3

- `docs why` can call `provenance.Parse` on a full message directly; the parsing shape `DecisionSlugsForPaths` uses is
  the same.
- Squash-merged bodies already parse correctly because they concatenate task messages. The `--fetch` fallback can build
  on the parsed `Task` entries without changing this reader.

## Files touched

- `docs/reference/commands.md`
- `internal/cli/docs_for_test.go`
- `internal/docs/adr.go`
- `internal/docs/adr_test.go`
- `internal/gitx/history.go`
- `internal/gitx/history_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: lint 6.3s, markdown 100ms, test 1m16.7s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
