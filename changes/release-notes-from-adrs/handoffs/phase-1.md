# Phase 1: Phase 1: Carry a breaking note from proposal to ADR

## Done

### Task 1: Add `breaking` to proposal front matter with `propose --breaking`, a `check` finding that reuses the summary rule, and the `done.go` copy into a new `docs.Decision`/`FrontMatter` field that `RenderDecision` writes; lint rejects `breaking` on non-decision docs. Update `docs/reference/change-files.md` (new `### breaking` section and table row), `docs/reference/doc-front-matter.md` (field and lint rule), and the `propose` flags in `docs/reference/commands.md`.

- Proposals accept a `breaking` string through `propose --breaking`, hand edits, and the scaffold template, and `check` validates it with the same one-sentence rule as `summary`.
- `done` copies the trimmed note into the ADR, `docs.FrontMatter` and `docs.Decision` carry it, and `RenderDecision` writes it.
- `docs lint` reports `breaking` on any non-decision doc.
- Updated `docs/reference/change-files.md`, `docs/reference/doc-front-matter.md`, and `docs/reference/commands.md`.

### Task 2: Tell proposal authors when to set it: add one rule to the embedded `gv-propose` skill in `internal/templates/files/skills/propose` and refresh the repo's installed copy, and add a `Breaking change` term to `GLOSSARY.md` (an addition, no amendment needed).

- Added one rule to the embedded `gv-propose` skill: set `breaking` with `--breaking <note>` or the front-matter field
  only when an upgrade needs a hand edit, and write one sentence naming what broke and the fix.
- Refreshed the installed copy at `.agents/skills/gv-propose/SKILL.md` so its body matches the template.
- Added a `Breaking change` term to `GLOSSARY.md` covering the proposal field, the ADR copy, and its place in release
  notes.

## Deviations

### Task 1

- `commands.md` and `doc-front-matter.md` are generated regions. I added the propose paragraph to the command's Long help and the rule to `LintRules`, then regenerated both docs with `good-vibes docs generate` instead of relying on hand edits.

### Task 2

- The installed skill copy was edited by hand instead of with `good-vibes update`. A `go run` build resolves to a dirty
  dev version, so `update` would have rewritten the copy's stamp to `dev-<rev>-dirty`; the hand edit keeps the existing
  `dev` stamp and leaves every other managed copy untouched.
- The glossary term says "the release notes" in prose rather than naming `good-vibes release notes`, because that
  command does not exist yet and `docs lint` rejects an unknown command name. The command's own task adds its glossary
  term.

## Open issues

None.

## Next-phase notes

### Task 1

The `breaking` field now flows through to the ADR front matter, so Task 2 can read `Doc.Meta.Breaking` directly. A future notes renderer should treat an empty value as not breaking; no backfill is needed.

### Task 2

Task 3 can add the `good-vibes release notes` command and then name it in the glossary. The `Breaking change` term
already describes where a set `breaking` note shows up, so that term needs no further edit.

## Files touched

- `.agents/skills/gv-propose/SKILL.md`
- `GLOSSARY.md`
- `docs/decisions/orchestration/empty-gate-guard.md`
- `docs/reference/change-files.md`
- `docs/reference/commands.md`
- `docs/reference/doc-front-matter.md`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/change/proposal.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/docs/decision.go`
- `internal/docs/decisionmeta.go`
- `internal/docs/decisionmeta_test.go`
- `internal/docs/doc.go`
- `internal/docs/rules.go`
- `internal/templates/files/proposal.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/templates/templates.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 300ms, markdown 100ms; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 1
