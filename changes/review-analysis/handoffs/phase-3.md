# Phase 3: Phase 3: Skill and docs

## Done

### Task 5: Add the embedded `analyze` skill (`name: gv-analyze`) with the rules above, including the lens suggestion rules, and the report path `.good-vibes/analysis/<timestamp>.md`; `init` writes it and `guide analyze` prints it

- Added the embedded `gv-analyze` skill at `internal/templates/files/skills/analyze/SKILL.md`. It reads the digest,
  renames clusters, chooses a guard per theme, applies the lens suggestion rules, weighs fired levers, and writes the
  report to `.good-vibes/analysis/<timestamp>.md`.
- `init` and `update` write the skill through the existing embedded-skill walk, and `good-vibes guide analyze` prints it
  with no registry change.
- Added `TestAnalyzeSkillRules` and an init assertion for the new skill, and raised the expected embedded skill count to
  eight.

### Task 6: Docs: add `good-vibes analyze` and the digest fields to `docs/reference/commands.md`, a guide that explains how to read the report and act on a lever or a lens suggestion, a note in `docs/concepts/orchestrated-runs.md` on what a run folder keeps for analysis, the skill list in `README.md` and `AGENTS.md`, and a glossary entry for **Digest** (the deterministic summary `analyze` builds from run history)

- Added `good-vibes analyze` to `docs/reference/commands.md` with its flags, text-view sections, and every top-level digest key, and regenerated the Changes command table.
- Added `docs/guides/analyze-reviews.md`: how to run the digest, read coverage and clusters, choose a guard, weigh a speed lever, and decide whether a lens is warranted.
- Noted in `docs/concepts/orchestrated-runs.md` which run-folder files `analyze` reads and how older runs degrade.
- Added `gv-analyze` to the README feature and quickstart lists and to the AGENTS skill note, with the embedded `agents.md` template kept in step; updated `docs/guides/agent-access.md`.
- Added the **Digest** glossary entry, declared `amends: [readme]` on the proposal for the README guard, and refreshed `docs/llms.txt`.

## Deviations

### Task 6

- The managed AGENTS block does not list every utility skill; a CLI test and the `gv-configure` ADR keep `gv-configure` and `gv-docs-prune` out of it. The block names only `gv-analyze` as the non-step skill.
- The new guide covers `internal/analyze` only. `internal/templates/files/skills/analyze` was dropped from `covers` because `agent-access` already covers the skills folder and lint warned about overlap.
- Raised the line budgets for `commands.md` (650 to 680) and `orchestrated-runs.md` (1240 to 1250) by the lines the new sections add; both keep their existing reasons.

## Open issues

### Task 5

- The design's skill check that a thin-history repo produces a "too thin" report is an agent behavior, not a unit test.
  Only the skill text and report path are asserted here.
- Task 6 still owns every living doc: the command reference, the report guide, the orchestrated-runs note, the
  README/AGENTS skill list, and the **Digest** glossary entry. No `docs/` file changed in this task.

### Task 6

- None for the docs. The earlier `defer-check:test` advice and the exact cluster thresholds remain Phase 3 review concerns, not doc drift.

## Next-phase notes

### Task 5

- The skill uses the digest field names exactly as `analyze --json` emits them, including `coverage`, `inventory`,
  `thresholds.lens_guidance_short_bytes`, `repeated_next_round`, and lever ids such as `defer-check:test`.
- The report timestamp uses UTC `YYYYMMDD-HHMMSS` so it sorts beside run folder ids.
- Update `TestAnalyzeSkillRules` if the report template or the required rules change in a later task.

### Task 6

- The guide is the person-facing counterpart to the `gv-analyze` skill. If the report template, lever statuses, or digest keys change, update both together.
- `good-vibes docs index` was run after adding the guide, so `docs/llms.txt` lists it.
- `go run ./cmd/good-vibes check` and `docs lint` pass; no new unit tests were added because this task only touches docs and the AGENTS template text.

## Files touched

- `AGENTS.md`
- `GLOSSARY.md`
- `README.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/agent-access.md`
- `docs/guides/analyze-reviews.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `internal/cli/cli_test.go`
- `internal/cli/skills_test.go`
- `internal/templates/files/agents.md`
- `internal/templates/files/skills/analyze/SKILL.md`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: docs 1.5s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
