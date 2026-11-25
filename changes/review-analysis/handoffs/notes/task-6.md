# Task 6: Phase 3: Skill and docs — Docs

## Done

- Added `good-vibes analyze` to `docs/reference/commands.md` with its flags, text-view sections, and every top-level digest key, and regenerated the Changes command table.
- Added `docs/guides/analyze-reviews.md`: how to run the digest, read coverage and clusters, choose a guard, weigh a speed lever, and decide whether a lens is warranted.
- Noted in `docs/concepts/orchestrated-runs.md` which run-folder files `analyze` reads and how older runs degrade.
- Added `gv-analyze` to the README feature and quickstart lists and to the AGENTS skill note, with the embedded `agents.md` template kept in step; updated `docs/guides/agent-access.md`.
- Added the **Digest** glossary entry, declared `amends: [readme]` on the proposal for the README guard, and refreshed `docs/llms.txt`.

## Deviations

- The managed AGENTS block does not list every utility skill; a CLI test and the `gv-configure` ADR keep `gv-configure` and `gv-docs-prune` out of it. The block names only `gv-analyze` as the non-step skill.
- The new guide covers `internal/analyze` only. `internal/templates/files/skills/analyze` was dropped from `covers` because `agent-access` already covers the skills folder and lint warned about overlap.
- Raised the line budgets for `commands.md` (650 to 680) and `orchestrated-runs.md` (1240 to 1250) by the lines the new sections add; both keep their existing reasons.

## Open issues

- None for the docs. The earlier `defer-check:test` advice and the exact cluster thresholds remain Phase 3 review concerns, not doc drift.

## Next-phase notes

- The guide is the person-facing counterpart to the `gv-analyze` skill. If the report template, lever statuses, or digest keys change, update both together.
- `good-vibes docs index` was run after adding the guide, so `docs/llms.txt` lists it.
- `go run ./cmd/good-vibes check` and `docs lint` pass; no new unit tests were added because this task only touches docs and the AGENTS template text.

## Commit

Document review analysis and the digest

Explain how to run `good-vibes analyze`, read the digest behind the `gv-analyze` report, and turn a cluster, speed lever, or lens suggestion into one concrete guard. Record what a run folder keeps for analysis and define the digest term.
