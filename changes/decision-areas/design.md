# Design: Group ADRs into areas with a bounded map

## Context

An ADR is a `docs.Doc` of type `decision`, rendered by `change` at close and written flat into the decisions folder.
Four seams matter:

- **`docs.FrontMatter`** has strict keys. `touched` is already decision-only; `related` must resolve to non-decision
  docs. A new key must be added here or every ADR that carries it fails to load on an older binary.
- **`change.Meta`** is the proposal front matter. `depends_on` is the model to copy: a slug list, validated by `check`,
  edited by a `propose` flag.
- **`closing.Prepare`** builds the check table for a close and calls `change.PlanDone`, which renders the ADR. The skip
  set from `--force` names each check. `cli done` and auto-close share this one recipe.
- **`docs/frontedit.go`** rewrites chosen front matter keys of a doc and keeps every other key and the body, as the
  summary fixer does. The area commands reuse it.
- **`docs.Scan.Maps`** renders the main map and, for a type with `own_map`, one `<dir>/llms.txt`. `WriteIndex` and
  `StaleIndexes` write and compare exactly the maps `Maps` returns.

```mermaid
flowchart LR
  META[change.Meta] -->|renderADR| FM[docs.FrontMatter]
  CFG[config.DocsConfig] --> LINT[docs lint]
  FM --> LINT
  FM --> MAPS["Scan.Maps: one flat typeMap"]
  FM --> FOR[docs for, docs list]
  PREP[closing.Prepare] --> META
```

## Approach

Two new facts per ADR, `area` and `replaces`, flow from the proposal to the ADR. A third, the declared area list, lives
in config. Everything else is derived: whether an ADR is live, which maps exist, and what they say.

```mermaid
flowchart LR
  CFG["config: docs.areas.&lt;name&gt;.summary"] -.-> CHECK[check, close, lint]
  PROP["proposal: area, replaces"] -->|good-vibes done| ADR["ADR: area, replaces"]
  CHECK -.->|area declared, replaces resolves| PROP
  ADR --> SCAN[docs.Scan]
  SCAN -->|live = nothing replaces it| MAPS["decisions/llms.txt + decisions/areas/&lt;area&gt;.txt"]
  SCAN --> FOR["docs for: area and replaced-by"]
  SCAN --> LIST["docs list --area"]
```

### Data

- **Config.** `[docs.areas.<name>]` holds one key, `summary`: one plain sentence that becomes the area's line in the top
  map. The name is the slug used in `area`. An empty table turns the feature off: no checks run and the map stays flat,
  as today. The `summary` follows the doc summary rule (`docs.lint.summary_max`).
- **Proposal.** `Meta.Area` (one declared name) and `Meta.Replaces` (slugs of closed changes, written the way
  `depends_on` is). `propose` gains `--area` and `--replaces`. `check` fails an active proposal when areas are declared
  and `area` is empty or undeclared, and when a `replaces` slug has no ADR in the decisions folder or names the change
  itself.
- **ADR.** `FrontMatter.Area` and `FrontMatter.Replaces`, both decision-only. `Replaces` holds ADR ids (`adr-<slug>`),
  the same ids `related` uses, so a reader resolves them without knowing the slug rule. `renderADR` converts slugs to
  ids with `ADRID`. An ADR is **live** when no other ADR lists it in `replaces`; this is computed from the scan, never
  stored, so an old ADR is never edited to mark it replaced.
- **Close.** `change.DoneOptions` gains the declared area names. `PlanDone` adds an `area` problem, with its own check
  name so `--force` can skip it, when areas are declared and the proposal has none. `closing.Prepare` fills the option
  from config.

### Maps

```mermaid
flowchart TD
  TOP["decisions/llms.txt<br/>one line per area: title, summary, live count, link"]
  TOP --> A1["decisions/areas/herdr.txt"]
  TOP --> A2["decisions/areas/runs.txt"]
  TOP --> UNS["decisions/areas/unsorted.txt<br/>only when an ADR has no area"]
  A1 --> LIVE["## Live: one line per ADR, sorted by id"]
  A1 --> REPL["## Replaced: one line each, names the replacing ADR"]
```

- `Scan.Maps` emits the top map plus one `areas/<area>.txt` per area that has an ADR, for a type with `own_map` when
  areas are declared. Areas sort by name in the top map, then `unsorted` last (TOML tables carry no order). ADRs sort by
  id inside an area map, as the flat map does today; ADRs carry no date, and an order that needs one would force a new
  field on every ADR.
- The `unsorted` bucket exists so a repo mid-migration still gets a complete map. Lint reports the missing area (`warn`
  for existing docs, `error` for changed ones, per `docs.lint`).
- Links in the top map resolve from `decisions/`; links in an area map resolve from `decisions/areas/`, so they go up
  one folder.
- **Orphans.** Removing or renaming an area leaves a stale `areas/<old>.txt`. `WriteIndex` deletes any `.txt` in the
  `areas/` folder that `Maps` did not return, and `StaleIndexes` reports one. The folder holds generated files only.

### Reorganizing

One flow handles an ADR with no area, an undeclared area, and a project that has changed shape. The binary reports and
applies; an agent proposes; a person approves.

```mermaid
flowchart TD
  STATUS["docs area: unsorted, undeclared, oversize"] --> AGENT["agent: read ADR summaries and touched paths"]
  AGENT --> PLAN["proposed area list + assignment"]
  PLAN --> PERSON{"person approves the list"}
  PERSON -->|no| AGENT
  PERSON -->|yes| CFG["edit docs.areas in good-vibes.toml"]
  CFG --> APPLY["docs area rename / set"]
  APPLY --> INDEX["docs index, docs lint"]
  INDEX -->|findings| STATUS
```

- **`docs area`** prints one table: each declared area with its live and replaced counts and a flag when live count
  passes the cap, then the unsorted ADR ids and each undeclared area name with its ids. `--json` prints the same for an
  agent.
- **`docs area set <area> <adr-id>...`** rewrites `area` on each ADR. The area must be declared and every id must be a
  decision doc. It checks every id before writing, so a bad id writes nothing.
- **`docs area rename <old> <new>`** rewrites every ADR whose area is `<old>`. `<new>` must be declared, so the order is
  edit config, run `rename`, then drop `<old>` from config. Renaming onto an existing area merges the two. A split is
  `set` with the ids that move.
- **Size cap.** `docs.lint.area_max_live` (default 25, `0` off) makes lint warn once per area whose live count passes
  it. The finding anchors to `good-vibes.toml` and is always a warning, since a split is advice, not a defect.
- **`propose`** prints the declared areas and their summaries after it scaffolds, so the proposal's author picks from
  the list.
- **Skill.** A new embedded `areas` skill walks the flow above: run `docs area`, read the ADRs, propose a list with a
  one-line summary each, ask a person to approve it, edit config, apply with the two commands, run `docs index` and
  `docs lint`. It also sets `replaces` by hand on a newer ADR whose prose says it replaces an older one, since lint
  checks the ids. It aims for a handful to a dozen areas, and tells the agent to touch only the `area` and `replaces`
  lines.

Rejected: an alias table in config (`renamed_from`) that lets old names keep working. It keeps stale names alive in
every ADR forever, and `rename` fixes the files in one step.

### Read surfaces

- `docs list --area <name>` filters like `--tag`.
- `docs for` shows each decision's area, and `(replaced by adr-x)` on a replaced one, in text and JSON. An agent that
  lands on a replaced ADR learns it is history without opening it.

### Rejected inside the design

- **Store `replaced_by` on the old ADR.** Needs an edit to history, and two ADRs can disagree about each other.
- **Date on the ADR for ordering.** Adds a field every ADR must backfill to fix an ordering that ids already give.
- **One `areas.txt` with every ADR grouped.** It is the flat map again with headings; it still grows per ADR.

## Verification

- **Lint.** A table test over a decision doc: area undeclared, area missing with areas declared, area missing with the
  list empty (passes), area on a non-decision doc, `replaces` to an unknown id, to a non-decision doc, to itself.
- **Close.** Close a change that sets `area` and `replaces`; the ADR carries `area: <name>` and `replaces: [adr-...]`.
  Close one with no area under a declared list; it fails with the `area` check and passes with `--force`. Close with no
  list declared; the ADR is unchanged from today's output (golden).
- **Maps.** A golden test on a three-area fixture with one replaced ADR and one unsorted ADR: the top map, each area
  map, the live/replaced split, link targets, and the count. A fixture with no declared areas renders today's flat map
  byte for byte.
- **Orphans.** Remove an area, run `docs index`, and the old `areas/<old>.txt` is gone; `StaleIndexes` names it first.
- **Read surfaces.** `docs list --area` and `docs for` output, text and JSON, with a replaced ADR in the result.
- **End to end.** In a temp repo: init, declare two areas, propose with `--area`, accept, design, close, then
  `docs lint` and `docs index` are clean and the area map lists the ADR as live.
- **Area commands.** `docs area` on a fixture with one unsorted ADR, one undeclared area, and one oversize area names
  each, in text and JSON. `set` with one bad id writes nothing. `rename` moves every ADR, merges onto an existing area,
  refuses an undeclared target, and leaves bodies and other keys byte-identical.
- **Size cap.** Lint warns once for an area over `area_max_live`, and not at the cap or with `0`.
- **Propose.** `propose` prints the declared areas when a list exists and nothing extra when it does not.
- **Skill.** The embedded skill is installed by `init` and `update`, and a template test checks it names both commands.
- **Backfill.** After Phase 4, `docs lint` reports no `area` finding on any ADR, and the top map is under 40 lines.
- Standard lint and test commands run at every phase.

## Risks

- **Close breaks for every run.** The close step runs at the end of an orchestrated run. A bug in the new check or
  render stops runs from closing. Golden tests for the no-list path guard the default, and the `area` check is skippable
  with `--force`.
- **Older binary reads a newer repo.** Strict front matter fails on `area`. The rollout order (binary first) is in the
  proposal; `min_version` in each repo's config backs it up.
- **Hand-edited maps drift.** Maps are generated and `StaleIndexes` already reports drift in the docs check. The new
  orphan check closes the one gap this change adds.
- **Bad area list.** Too few areas rebuilds the flat map in one bucket; too many scatters it. The skill asks a person to
  approve the list first, and the size cap warns when an area grows too big.
- **A bulk rewrite goes wrong.** `set` and `rename` check every target before writing and touch only the `area` line,
  and git reverts the rest.
- **Existing active changes fail `check`.** Once the list is declared, each open proposal needs an area. Phase 4 sets
  them, and `check` names any it missed.

## TODO

### Phase 1: Declare areas and carry them into ADRs

Complexity: medium (the field crosses config, front matter, lint, the proposal, and the close recipe, and the no-list
path must stay byte-identical)

Risk: medium (the close step runs at the end of every orchestrated run, and its checks are covered mostly by golden and
table tests)

- [x] Add `[docs.areas.<name>]` with `summary` to config (validated, with the key table and defaults updated), add
      decision-only `area` and `replaces` to doc front matter, and lint them: area declared, replaces resolves to a
      decision and is not self. A repo with no declared areas runs none of these checks. Docs: `reference/config.md` key
      table, `reference/doc-front-matter.md` fields and lint rules.
- [x] Add `area` and `replaces` to the proposal, with `propose --area` and `--replaces`, `check` rules for both, and a
      close that copies them into the ADR (`replaces` as ADR ids) and fails with an `area` check, skippable by
      `--force`, when areas are declared and the proposal has none. Update the proposal template and the `propose` and
      `close` skills, then refresh the repo's installed skills with `good-vibes update`. Docs:
      `reference/change-files.md` proposal fields, `reference/commands.md` propose flags and close checks.

### Phase 2: Build the two-level map

Complexity: medium (a second map shape, orphan cleanup in the writer and the staleness check, and a derived
live/replaced state shared with the lookup)

Risk: medium (the map is what every agent reads first, and tests check its text but not how an agent reads it)

- [x] Render the top map and one `areas/<area>.txt` per area when areas are declared, split into live and replaced ADRs
      with an `unsorted` bucket, keep the flat map when none are declared, and make `docs index` delete orphan area maps
      and `StaleIndexes` report them. Amend the glossary: redefine **ADR map** as the generated top map plus one map per
      area, and add the **Area** term. Docs: `concepts/living-docs.md` where it describes the decision map.
- [x] Add `docs list --area <name>` and show the area, and `(replaced by <id>)` on a replaced ADR, in `docs for` text
      and JSON. Docs: `reference/commands.md` for both commands.

### Phase 3: Reorganize with code

Complexity: medium (new commands share the front matter rewrite with the summary fixer, and a rename must stay all or
nothing)

Risk: medium (the commands rewrite many ADRs at once, and tests check the text of each file but not an agent's use of
them)

- [x] Add `docs area` (status, with `--json`), `docs area set`, and `docs area rename`, each all or nothing and touching
  only the `area` line. Docs: `reference/commands.md` for the three commands.
- [x] Add the `docs.lint.area_max_live` warning (default 25) and make `propose` print the declared areas with their
  summaries. Docs: `reference/config.md` key table, `reference/commands.md` for `propose`.

### Phase 4: Add the reorganize skill and use it here

Complexity: medium (the skill must make a judgment flow reliable for an agent, and the first run assigns 118 ADRs)

Risk: low (the skill is prose, the edits are one front matter line per file, `docs lint` flags any miss, and git reverts
it)

- [x] Add the embedded `areas` skill, install it with `init` and `update`, test it is listed and names both commands,
  and refresh the repo's installed skills with `good-vibes update`. Docs: a guide, `guides/reorganize-adr-areas.md`,
  for when to reorganize and how to run the flow; `guides/agent-access.md` where it lists the skills.
- [x] Run the skill on this repo. Propose an area list with a one-line summary each and ask a person to approve it (a
      blocker in an orchestrated run) before writing anything. Then declare it in `good-vibes.toml`, assign every ADR
      with `docs area set`, set `replaces` on each ADR whose prose says it replaces another, set `area` on every open
      change and on this change's own proposal, and run `good-vibes docs index`. `docs lint`, `check`, and `docs index`
      pass, and the top map is under 40 lines. Docs: rewrite the decisions line in `README.md` only if it names a flat
      list.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
