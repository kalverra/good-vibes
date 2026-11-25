# Task 3: Build the two-level map

## Done

- When `docs.areas` is declared, `docs/decisions/llms.txt` is now a top map with one line per area (title, summary, live
  and replaced counts, link) and each `docs/decisions/areas/<area>.txt` lists that area's ADRs, live first then replaced,
  each replaced ADR naming the ADR that replaced it.
- ADRs with no area land in `areas/unsorted.txt`, sorted last in the top map; ADRs sort by id inside each area.
- With no declared areas the decision map is byte-for-byte the old flat `<dir>/llms.txt`.
- `docs index` deletes every `.txt` in an own-map type's `areas/` folder that the current scan would not write, and
  `StaleIndexes` reports those orphans before other drift.
- Amended the glossary's **ADR map** entry, added the **Area** term, and described the two-level map in
  `docs/concepts/living-docs.md`.

## Deviations

- The design says a type with `own_map` gets area maps, but only decision docs can carry `area`. Area maps therefore
  apply to the decision type; other own-map types keep their flat map.
- The design does not name a shape for each line, so the top map reads
  `- [Herdr](areas/herdr.txt): summary. 3 live, 1 replaced.` and an area map uses `## Live` / `## Replaced`.
- The design does not say what to do with an undeclared area whose name is not a valid slug. Those ADRs fall into
  `unsorted`, so an arbitrary `area` value cannot write outside the `areas/` folder.

## Open issues

- Declared areas with no ADR get no map and no top-map line. They stay invisible until an ADR claims them, which matches
  "one map per area that has an ADR" but may surprise someone who just declared an area.
- `unsorted` is a reserved bucket name, but config does not forbid declaring an area called `unsorted`. A project that
  does would merge that area with the no-area bucket.
- Area map shape is not enforced by a command contract yet; Phase 3's `docs area` counts must keep using the same live
  definition (no other ADR lists this id in `replaces`).

## Next-phase notes

- `Scan.Areas` is populated from `config.DocsConfig.Areas`, so read surfaces can tell declared from undeclared names
  without reloading config.
- `replacedBy(docs []*Doc)` in `internal/docs/index.go` is the shared live/replaced computation. `docs for` can call it
  directly from the same package; `docs list --area` should filter on `Meta.Area`.
- `areaBuckets`, `areaMapDir`, and `areaLink` are package helpers the read surfaces can reuse for counts and links.
- The golden files are `internal/docs/testdata/areas-top.txt`, `areas-docs.txt`, `areas-herdr.txt`, `areas-runs.txt`, and
  `areas-unsorted.txt`; extend them rather than inline strings when the map shape changes.
- Orphan cleanup runs for every own-map type, so adding a second own-map type does not need a change here.

## Commit

Render ADR maps by area

The decisions map grew with every ADR, so a reader paid for all history before reaching a live decision. Split it into a
small top map of areas plus one live/replaced map per area when areas are declared, leaving the flat map untouched for
projects that declare none.
