# Phase 2: Phase 2: Short, actionable doc findings and docs adopt

## Done

### Task 2: Make every docs and check finding message path-free (sentinel `ErrNoFrontMatter`, relative paths in `highLevelError`), add a `Fix` field set by rules that have one, and route `check`, `docs lint`, `docs names`, and `docs fences` through one printer that groups five or more matching warnings into a count line with the fix, with a `--verbose` flag that lists every finding. Update `docs/reference/commands.md`.

- Added `docs.ErrNoFrontMatter` and made `Load`, `LoadHighLevel`, and `ParseDoc` return a path-free message, so check and docs findings no longer print absolute paths.
- Added `Fix` to `docs.Finding` and `check.Finding`, setting `good-vibes docs adopt` for missing front matter, `good-vibes docs area sync` for a misfiled ADR, `good-vibes docs index` for a stale index, and the update command for managed copies.
- Added one `printFindings` printer used by `check`, `docs lint`, `docs names`, and `docs fences`; five or more matching warnings collapse into a count line with the fix, and errors always print one per file.
- Added `--verbose` to those four commands, with tests for grouping, the small-group cutoff, relative paths, and the sentinel.
- Regenerated `docs/reference/commands.md` and added the task 1 high-level-doc prose to its `defaults.toml` source so `docs generate --check` and `check` pass.

### Task 3: Add `good-vibes docs adopt [path...] [--dry-run]` backed by `Scan.Adopt`, guessing id, title, type, and summary as the Approach table says and printing each choice with its reason; have `init` print the adopt hint when docs without front matter exist. Document the command in `docs/reference/commands.md` and `docs/reference/doc-front-matter.md`.

- Added `Scan.Adopt` in `internal/docs/adopt.go`, which prepends front matter to docs that have none, skips high-level and already-adopted docs, and guesses id, title, type, and summary with a recorded reason.
- Added `good-vibes docs adopt [path...] [--dry-run]`, printing each guess and the type reason, then the `Next: review types and summaries, then good-vibes docs index` line.
- Made `init` count docs still missing front matter and print `found N docs without front matter: good-vibes docs adopt`.
- Documented the command in `docs/reference/commands.md` and `docs/reference/doc-front-matter.md`, both regenerated from their sources.
- Added docs and CLI tests for dry runs, a second no-op run, folder and keyword type guesses, distinct ids for same-stem files, unchanged body bytes, path filtering, and the init hint.

## Deviations

### Task 3

None. Parent-folder prefixing happens only when a stem clashes, so the first of two same-stem files keeps the bare id and the later one gains its folder prefix.

## Open issues

### Task 2

- `docs adopt` is not implemented yet; the fix string points at the command task 3 adds. Until then, a reader who follows it gets an unknown command.
- The grouped line says "docs have" for every rule. A non-doc warning that repeats five times would read a little oddly, but no current rule does that.

### Task 3

- A file that opens with `---` but has no valid closing block is skipped rather than adopted, because prepending a second header would corrupt it. It keeps its `front-matter` finding.
- A keyword type such as `reference` is chosen only when that type is configured; otherwise the guess falls through to `guide` or the folder type.

## Next-phase notes

### Task 2

- `printFindings` and `findingLine` live in `internal/cli/findings.go`; `docs.Finding.Fix` and `check.Finding.Fix` are ready for `docs adopt` to use.
- Add `docs adopt` next and keep its fix string aligned with the one already emitted here.

### Task 3

- Phase 3's `gv-adopt` skill should run `docs adopt --dry-run` first and tell the reader to review every guessed type and summary in `git diff`.
- The grouped `front-matter` finding already prints `good-vibes docs adopt` as its fix, so the command and the hint agree.

## Files touched

- `docs/reference/commands.md`
- `docs/reference/doc-front-matter.md`
- `internal/check/check.go`
- `internal/cli/check.go`
- `internal/cli/cli_test.go`
- `internal/cli/docs_cmds.go`
- `internal/cli/findings.go`
- `internal/cli/findings_internal_test.go`
- `internal/cli/init.go`
- `internal/cli/reference.go`
- `internal/config/defaults.toml`
- `internal/docs/adopt.go`
- `internal/docs/adopt_test.go`
- `internal/docs/areas.go`
- `internal/docs/doc.go`
- `internal/docs/docgen.go`
- `internal/docs/docs_test.go`
- `internal/docs/highlevel.go`
- `internal/docs/lint.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: gv-fix 300ms, lint 6.6s, markdown 0s, test 1m23.8s, test-runs 1m34.4s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
