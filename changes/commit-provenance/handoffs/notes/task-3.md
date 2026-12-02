# Task 3 notes

## Done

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

- `DecisionSlugsForPaths` still returns any parsed slug, including one that names no ADR. `AddHistoryMatches` drops the
  unknown ones, so callers that use the raw list must filter.
- A body `ADR` value yields only its base file stem. A path that is not `.md` is ignored.

## Next-phase notes

- `docs why` can call `provenance.Parse` on a full message directly; the parsing shape `DecisionSlugsForPaths` uses is
  the same.
- Squash-merged bodies already parse correctly because they concatenate task messages. The `--fetch` fallback can build
  on the parsed `Task` entries without changing this reader.

## Commit

Read provenance trailers in docs history

Commits now name their change in the body, so reading only subjects missed every per-task run and any ADR whose file
moved. History lookups read the trailers and fall back to the ADR id when the path no longer matches the slug.
