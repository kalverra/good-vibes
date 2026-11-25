---
slug: decision-areas
run: 20261125-214652-decision-areas
outcome: done
generated: 2026-11-25T23:33:01Z
---

# Run summary: decision-areas

## Outcome

- Status: done
- Branch: decision-areas
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 4
- Checkpoints: 9
- Duration: 55m37s
- Cost: $1.39
- Fresh input tokens: 1105603
- Cache read tokens: 39486810
- Cache write tokens: 132287
- Output tokens: 234416

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 39198783 | $0.83 |
| claude-sonnet-5-5 | 1760333 | $0.56 |

## Phases

### Phase 1: Declare areas and carry them into ADRs

Tasks:

- [x] Add `[docs.areas.<name>]` with `summary` to config (validated, with the key table and defaults updated), add decision-only `area` and `replaces` to doc front matter, and lint them: area declared, replaces resolves to a decision and is not self. A repo with no declared areas runs none of these checks. Docs: `reference/config.md` key table, `reference/doc-front-matter.md` fields and lint rules.
- [x] Add `area` and `replaces` to the proposal, with `propose --area` and `--replaces`, `check` rules for both, and a close that copies them into the ADR (`replaces` as ADR ids) and fails with an `area` check, skippable by `--force`, when areas are declared and the proposal has none. Update the proposal template and the `propose` and `close` skills, then refresh the repo's installed skills with `good-vibes update`. Docs: `reference/change-files.md` proposal fields, `reference/commands.md` propose flags and close checks.

Phase totals: 2 checkpoints, 13m58s, $0.25, 13981247 input / 58370 output / 13666320 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `[docs.areas.<name>]` with `summary` to config (validated, with the key table and defaults updated), add decision-only `area` and `replaces` to doc front matter, and lint them: area declared, replaces resolves to a decision and is not self. A repo with no declared areas runs none of these checks. Docs: `reference/config.md` key table, `reference/doc-front-matter.md` fields and lint rules.

- Added `[docs.areas.<name>]` with a validated `summary` to the docs config, plus `AreaNames` and `ValidAreaName` helpers.
- Added the decision-only `area` and `replaces` keys to doc front matter.
- Added lint rules: a declared area is required when areas exist, an area must be declared, `replaces` ids must resolve
  to another decision doc, and neither key is allowed on a living doc. No declared areas skips all of them.
- Updated the config defaults and key table generator, and documented the config table, front matter fields, and lint
  rules. The config reference budget rose from 900 to 930 lines for the new section.
- Added config validation tests and a lint table test covering the declared, missing, undeclared, non-decision, unknown,
  self, and disabled cases.

### Task 2: Add `area` and `replaces` to the proposal, with `propose --area` and `--replaces`, `check` rules for both, and a close that copies them into the ADR (`replaces` as ADR ids) and fails with an `area` check, skippable by `--force`, when areas are declared and the proposal has none. Update the proposal template and the `propose` and `close` skills, then refresh the repo's installed skills with `good-vibes update`. Docs: `reference/change-files.md` proposal fields, `reference/commands.md` propose flags and close checks.

- Added proposal `area` and `replaces`, scaffolded by `propose --area` and `--replaces` and written by the proposal
  template.
- `check` now fails an active proposal with no declared area, an undeclared area, or a broken `replaces` entry (invalid
  slug, duplicate, itself, or no ADR in the decisions folder).
- Close copies `area` unchanged and `replaces` as `adr-<slug>` ids into the ADR, and adds a forceable `area` check when
  the repo declares areas and the proposal has none.
- Updated the proposal and close skills, ran `good-vibes update` to refresh `.agents/skills`, and documented the new
  proposal fields and the `propose` and close behavior.

### Phase 2: Build the two-level map

Tasks:

- [x] Render the top map and one `areas/<area>.txt` per area when areas are declared, split into live and replaced ADRs with an `unsorted` bucket, keep the flat map when none are declared, and make `docs index` delete orphan area maps and `StaleIndexes` report them. Amend the glossary: redefine **ADR map** as the generated top map plus one map per area, and add the **Area** term. Docs: `concepts/living-docs.md` where it describes the decision map.
- [x] Add `docs list --area <name>` and show the area, and `(replaced by <id>)` on a replaced ADR, in `docs for` text and JSON. Docs: `reference/commands.md` for both commands.

Phase totals: 2 checkpoints, 12m1s, $0.15, 5955993 input / 49351 output / 5780254 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Render the top map and one `areas/<area>.txt` per area when areas are declared, split into live and replaced ADRs with an `unsorted` bucket, keep the flat map when none are declared, and make `docs index` delete orphan area maps and `StaleIndexes` report them. Amend the glossary: redefine **ADR map** as the generated top map plus one map per area, and add the **Area** term. Docs: `concepts/living-docs.md` where it describes the decision map.

- When `docs.areas` is declared, `docs/decisions/llms.txt` is now a top map with one line per area (title, summary, live
  and replaced counts, link) and each `docs/decisions/areas/<area>.txt` lists that area's ADRs, live first then replaced,
  each replaced ADR naming the ADR that replaced it.
- ADRs with no area land in `areas/unsorted.txt`, sorted last in the top map; ADRs sort by id inside each area.
- With no declared areas the decision map is byte-for-byte the old flat `<dir>/llms.txt`.
- `docs index` deletes every `.txt` in an own-map type's `areas/` folder that the current scan would not write, and
  `StaleIndexes` reports those orphans before other drift.
- Amended the glossary's **ADR map** entry, added the **Area** term, and described the two-level map in
  `docs/concepts/living-docs.md`.

### Task 4: Add `docs list --area <name>` and show the area, and `(replaced by <id>)` on a replaced ADR, in `docs for` text and JSON. Docs: `reference/commands.md` for both commands.

- `docs list --area <name>` filters docs on `Meta.Area`, alongside `--type` and `--tag`.
- `docs for` prints an `AREA` column for decisions (`-` when empty) and appends `(replaced by adr-x)` to a replaced ADR's
  summary line.
- `docs for --json` adds `area` and `replaced_by` to each decision match, both omitted when empty, so living matches keep
  their old shape.
- Added `Scan.ReplacedBy()` in `internal/docs/lookup.go` so the CLI shares the map's live/replaced rule.
- Documented both commands in `docs/reference/commands.md` and regenerated the command table for `--area`.

### Phase 3: Reorganize with code

Tasks:

- [x] Add `docs area` (status, with `--json`), `docs area set`, and `docs area rename`, each all or nothing and touching only the `area` line. Docs: `reference/commands.md` for the three commands.
- [x] Add the `docs.lint.area_max_live` warning (default 25) and make `propose` print the declared areas with their summaries. Docs: `reference/config.md` key table, `reference/commands.md` for `propose`.

Phase totals: 2 checkpoints, 14m33s, $0.24, 11899982 input / 62578 output / 11596230 cache read / 0 cache write tokens

Checkpoints: task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `docs area` (status, with `--json`), `docs area set`, and `docs area rename`, each all or nothing and touching only the `area` line. Docs: `reference/commands.md` for the three commands.

- `docs area` prints each declared area with its live and replaced ADR counts, then the unsorted ADR ids and each
  undeclared area name with its ids; `--json` prints the same report as `areas`, `unsorted`, and `undeclared`.
- `docs area set <area> <adr-id>...` and `docs area rename <old> <new>` validate the area and every target before
  writing, then rewrite only the `area` key through the shared front matter editor. Rename merges onto an existing area.
- The docs package gained `Scan.AreaStatus`, `Scan.SetArea`, and `Scan.RenameArea`, with tests for counts, bad ids,
  undeclared targets, no-op rewrites, merge, and byte-identical bodies.
- `tools/docgen` now lists a runnable parent command above its subcommands, so the generated docs table carries a
  `docs area [--json]` row.
- `reference/commands.md` documents the three commands and its budget was raised for the new rows and prose.

### Task 6: Add the `docs.lint.area_max_live` warning (default 25) and make `propose` print the declared areas with their summaries. Docs: `reference/config.md` key table, `reference/commands.md` for `propose`.

- Added `docs.lint.area_max_live` (default 25, `0` off) to `LintConfig`, the embedded defaults, and the config key table;
  negative values fail validation.
- Lint now warns once per declared area whose live count exceeds the cap with an `area-size` finding anchored to
  `good-vibes.toml`. The finding is always a warning, and replaced ADRs do not count toward the cap.
- `docs area` flags an over-cap area in a fourth `OVER` column (`over` or `-`), and `--json` carries `over_cap` on each
  area. `Scan` now carries `AreaMaxLive` from config so the status and lint use one number.
- `propose` prints the declared areas and their summaries after it writes the proposal, and prints nothing extra when no
  areas are declared.

### Phase 4: Add the reorganize skill and use it here

Tasks:

- [x] Add the embedded `areas` skill, install it with `init` and `update`, test it is listed and names both commands, and refresh the repo's installed skills with `good-vibes update`. Docs: a guide, `guides/reorganize-adr-areas.md`, for when to reorganize and how to run the flow; `guides/agent-access.md` where it lists the skills.
- [x] Run the skill on this repo. Propose an area list with a one-line summary each and ask a person to approve it (a blocker in an orchestrated run) before writing anything. Then declare it in `good-vibes.toml`, assign every ADR with `docs area set`, set `replaces` on each ADR whose prose says it replaces another, set `area` on every open change and on this change's own proposal, and run `good-vibes docs index`. `docs lint`, `check`, and `docs index` pass, and the top map is under 40 lines. Docs: rewrite the decisions line in `README.md` only if it names a flat list.

Phase totals: 3 checkpoints, 13m37s, $0.73, 8238804 input / 53342 output / 7844932 cache read / 132287 cache write tokens

Checkpoints: task-7, task-8, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Add the embedded `areas` skill, install it with `init` and `update`, test it is listed and names both commands, and refresh the repo's installed skills with `good-vibes update`. Docs: a guide, `guides/reorganize-adr-areas.md`, for when to reorganize and how to run the flow; `guides/agent-access.md` where it lists the skills.

- Added the embedded `areas` skill at `internal/templates/files/skills/areas/SKILL.md`. It walks the status, proposal,
  config edit, `docs area set` / `docs area rename`, hand-set `replaces`, and `docs index` / `docs lint` flow.
- `init` and `update` install it through the existing `templates.SkillNames` walk. A test runs both and checks the
  installed bytes; another checks the skill is listed and names both area commands.
- Refreshed the repo's own installed skills with the local binary: `.agents/skills/gv-areas/SKILL.md` now exists and
  matches the embedded copy.
- Added `docs/guides/reorganize-adr-areas.md` for when the area list needs work and how to run the flow, and registered
  it in `docs/llms.txt` with `docs index`.
- Added `gv-areas` to the skill lists in `docs/guides/agent-access.md` and `docs/reference/commands.md`.

### Task 8: Run the skill on this repo. Propose an area list with a one-line summary each and ask a person to approve it (a blocker in an orchestrated run) before writing anything. Then declare it in `good-vibes.toml`, assign every ADR with `docs area set`, set `replaces` on each ADR whose prose says it replaces another, set `area` on every open change and on this change's own proposal, and run `good-vibes docs index`. `docs lint`, `check`, and `docs index` pass, and the top map is under 40 lines. Docs: rewrite the decisions line in `README.md` only if it names a flat list.

- Proposed nine areas with one-line summaries in a blocker and got a person's approval before writing. Declared them
  in `good-vibes.toml`: `runs`, `orchestration`, `review`, `docs`, `changes`, `agents`, `herdr`, `tui`, and `release`.
- Assigned all 119 ADRs with `good-vibes docs area set`; `docs area` reports no unsorted or undeclared ADRs.
- Set `replaces: [adr-herdr-app]` on `adr-agy-reviewer-permissions` and `replaces: [adr-herdr-board]` on
  `adr-live-run-view`, the two ADRs whose prose says it supersedes an earlier one.
- Added `area` to the eight open proposals: `docs` for `adr-front-matter`, `decision-areas`, and
  `review-and-security-docs`; `changes` for `design-accept`; `runs` for `land-batch` and `stacked-runs`; `review` for
  `review-prs` and `shared-check-slots`.
- Ran `good-vibes docs index`. The top map is 15 lines with one line per area, and each area has its own map under
  `docs/decisions/areas/`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/change-lifecycle.md — updated
- docs/guides/git-hooks.md — still true: pre-commit still runs `check --fast` over proposals, and the new `area` and `replaces` findings are part of that proposal check. No claim in the guide changed. (claude@claude-sonnet-5-5)
