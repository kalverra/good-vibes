# Task 3 note

## Done

- Added `Scan.Adopt` in `internal/docs/adopt.go`, which prepends front matter to docs that have none, skips high-level and already-adopted docs, and guesses id, title, type, and summary with a recorded reason.
- Added `good-vibes docs adopt [path...] [--dry-run]`, printing each guess and the type reason, then the `Next: review types and summaries, then good-vibes docs index` line.
- Made `init` count docs still missing front matter and print `found N docs without front matter: good-vibes docs adopt`.
- Documented the command in `docs/reference/commands.md` and `docs/reference/doc-front-matter.md`, both regenerated from their sources.
- Added docs and CLI tests for dry runs, a second no-op run, folder and keyword type guesses, distinct ids for same-stem files, unchanged body bytes, path filtering, and the init hint.

## Deviations

None. Parent-folder prefixing happens only when a stem clashes, so the first of two same-stem files keeps the bare id and the later one gains its folder prefix.

## Open issues

- A file that opens with `---` but has no valid closing block is skipped rather than adopted, because prepending a second header would corrupt it. It keeps its `front-matter` finding.
- A keyword type such as `reference` is chosen only when that type is configured; otherwise the guess falls through to `guide` or the folder type.

## Next-phase notes

- Phase 3's `gv-adopt` skill should run `docs adopt --dry-run` first and tell the reader to review every guessed type and summary in `git diff`.
- The grouped `front-matter` finding already prints `good-vibes docs adopt` as its fix, so the command and the hint agree.

## Commit

feat(docs): Adopt docs without front matter

An existing repo arrives with hundreds of docs that predate good-vibes, so the first lint run buries the fix under one finding per file. `docs adopt` writes the missing header with reviewable guesses, and init points at it when old docs remain.
