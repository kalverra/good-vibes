# Close-out

## Overview

ADRs stay flat files, but each now declares an `area`, and the generated map has two levels. This repo's 119 ADRs are
assigned to nine areas, and `docs/decisions/llms.txt` is 15 lines.

```mermaid
flowchart LR
  subgraph before["Before"]
    B1["proposal"] --> B2["ADR in a flat decisions folder"]
    B2 --> B3["llms.txt: every ADR, grows per ADR"]
  end
  subgraph after["After"]
    C1["config: docs.areas.NAME.summary"] -.->|"declares"| C2["proposal: area, replaces"]
    C2 -->|"done"| C3["ADR: area, replaces"]
    C3 --> C4["llms.txt: one line per area"]
    C4 --> C5["decisions/areas/NAME.txt: live, then replaced"]
    C6["docs area: status, set, rename"] --> C3
    C7["lint: area, replaces, area-size"] -.-> C3
  end
  B3 -.->|"replaced by"| C4
```

## Consequences

- **Easier:** the first map a reader opens is bounded by the area count, not the ADR count: nine areas and 15 lines over
  119 ADRs.
- **Easier:** topic discovery takes two steps: the top map, then one area map, with ADRs sorted by id inside it.
- **Easier:** a reader can tell live from replaced without opening files. Both levels of the map mark replaced ADRs and
  name the replacement, and `docs for` shows the same in text and JSON.
- **Easier:** close carries the proposal's `area` and `replaces` into the ADR, and rejects a missing or undeclared area
  before it writes, so a close cannot leave an ADR that fails `docs lint`.
- **Easier:** one flow handles the first backfill, a rename, a merge, a split, and a later rethink: `docs area`, a config
  edit, `set` or `rename`, `docs index`, `docs lint`, with the `areas` skill walking it.
- **Easier:** removing or renaming an area leaves no stale map. `docs index` deletes orphan area maps and the docs check
  reports them first.
- **Harder:** once a repo declares areas, every ADR and every open proposal needs one. A close without one fails, and
  `--force` is the only skip.
- **Harder:** the declared list in config and the `area` values on ADRs are two places that must agree. Only the ADR
  side has a command; config is edited by hand.
- **Harder:** an older binary rejects the new keys, so a checkout needs a binary at least as new as its docs.
- **Harder:** a bulk move is not a transaction. `set` and `rename` validate and read every target before writing, but an
  I/O failure partway through leaves the earlier files changed.
- **Revisit:** the size cap counts live ADRs only, so an area can hold unlimited replaced history without warning.
- **Revisit:** picking an area is still a judgment call. The skill and the person's approval carry it; nothing checks
  that an assignment is right.

## Alternatives considered

- **A folder per area.** The best browsing surface, but a slug's path is how close, check, dependency lookup, landing,
  and the git-history lookup find an ADR. A move touches all of them, and areas drift, so a drifting folder means a move
  and broken links. Areas as a field make a correction one line.
- **A folder per month.** Needs no judgment and never overflows, but it groups by when, not by what: it fixes the folder
  size and none of the discovery problem.
- **Derive the area from `touched`.** Fully automatic, but the paths are too coarse (`cli` and `orchestrate` each cover
  about a sixth of the ADRs), and many ADRs span two.
- **Free-form `tags`.** Already exists, but unchecked tags drift into near-duplicates, and a map cannot be bounded by a
  list nobody curates.
- **Store `replaced_by` on the old ADR.** That edits history, and two ADRs could disagree about each other. Pointing the
  new ADR at the old one also means an old ADR is never touched.
- **A date field to order ADRs.** Every ADR would need a backfill to fix an order ids already give.
- **One `areas.txt` with every ADR grouped under headings.** That is the flat map again: it still grows per ADR.
- **An alias table for renamed areas.** Old names would stay alive in every ADR forever; `rename` fixes the files in one
  step.

## Implementation notes

- The design said any `own_map` type gets area maps, but only decision docs can carry `area`, so area maps are
  decision-only and other own-map types keep their flat map.
- The design left several shapes open. Chosen: a top line such as
  `- [Herdr](areas/herdr.txt): summary. 11 live, 2 replaced.`, area maps split into `## Live` and `## Replaced`, an
  `OVER` column and `over_cap` JSON field for the cap, and the `area-size` lint rule with default 25.
- The design did not say what happens to an `area` value that is not a valid slug. The maps put those ADRs in
  `unsorted` so an arbitrary value cannot write outside `areas/`, while `docs area` lists the name as undeclared so its
  ids stay visible and `set` or `rename` can fix them. The two views can disagree about which bucket holds those ADRs.
- A declared area with no ADR gets no map and no top-map line, so a newly declared area stays invisible until something
  claims it.
- Two review findings are worth carrying forward. Close now rejects a declared-but-missing area, not just an empty one,
  because the first version could write an ADR that failed lint and then delete the change folder. And orphan map
  deletion and stale reporting share one helper, so the two paths cannot drift.
- `docs area set` and `rename` apply to ADRs only; a proposal's `area` and `replaces` have no CLI editor and are written
  by hand or by `propose --area` / `--replaces`. The checks and lint still catch a wrong value.
- `area-size` is always a warning, so `docs lint` exits zero on a cap finding alone. The cap ignores replaced ADRs.
- `docs for` text gained an `AREA` column, so a tool that parsed it by column position changes. JSON is the stable
  surface. No tool in this repo parsed the text.
- The installed binary had to be refreshed before the backfill; an older one fails on `area` in proposal front matter
  and on `docs.areas.*` in config.

## Follow-ups

- Finish the `replaces` backfill. `adr-complexity-risk-ratings` says it replaces `effort` but does not set
  `replaces: [adr-effort-ratings]`, and the `herdr-panel` → `herdr-panel-redesign` → `herdr-panel-consolidate` chain
  still shows every ADR as live. Add the missing `replaces` lines and rerun `docs index`.
- Reserve `unsorted` in config validation, or rename the bucket, so a project cannot declare an area that merges with
  the no-area bucket.
- Decide whether a declared area with no ADR should appear in the top map with a zero count, or whether `docs area` or
  lint should warn that a declared area is empty.
- Make `docs area` and the maps agree on undeclared names: today a valid-slug undeclared area gets its own map line with
  `(no summary)` and also appears under `undeclared`, while a non-slug value appears only under `undeclared` and lands
  in `unsorted`. Add a distinct invalid bucket, or report both views the same way.
- Add a command or `check --fix` path that sets a proposal's `area` and `replaces` after scaffolding, so an open
  proposal does not need a hand edit to pass `check`.
- Make the area map text a checked contract: add a doc section or a shape golden that other tools can rely on, rather
  than only the current golden files.
- If partial bulk writes matter, make `set` and `rename` roll back or resume: write all files to temporaries and rename
  them, or record the completed targets so a rerun finishes the move.
