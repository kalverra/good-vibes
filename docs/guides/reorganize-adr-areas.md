---
id: reorganize-adr-areas
title: Reorganize ADR areas
type: guide
summary: Decide when the ADR area list needs work, then propose, declare, and apply a small set of areas that keeps the decisions map readable.
tags: [docs, decisions, adr, areas, skills]
related: [living-docs, commands, config, doc-front-matter, agent-access]
covers:
  - internal/docs/areaops.go
  - internal/docs/areas.go
  - internal/docs/relocate.go
---

# Reorganize ADR areas

The decisions map stays small by grouping ADRs into a declared area list. The binary reports and rewrites; an agent
proposes the list; a person approves it.

## When to reorganize

Run `good-vibes docs area` when you suspect the list no longer fits:

- **Unsorted ADRs.** They carry no `area` and collect in `areas/unsorted.txt`. A repo that declares no areas is not
  behind; declaring the first area turns on the rule for every ADR.
- **Undeclared areas.** An ADR names an area the config no longer declares, usually after a rename or a removed table.
- **An oversize area.** Lint's `area-size` warning says a declared area holds more live ADRs than
  `docs.lint.area_max_live` (25 by default).
- **A changed project shape.** New subsystems arrived, or old ones merged, and the current names no longer tell a reader
  where to look.

Reworking the list changes every reader's map, so do it inside a change and let a person approve the result.

## Steps

1. Read the status:

   ```sh
   good-vibes docs area
   good-vibes docs area --json
   ```

   The text view shows each declared area's live and replaced counts and an `over` flag, then the unsorted ids, then
   each undeclared area with its ids. `--json` prints `areas`, `unsorted`, and `undeclared`, with `over_cap` on each
   area.

2. Read the decisions that need a home. Use each ADR's `summary` and `touched` paths, and group by the subject a reader
   would look for, not by the folder a file happens to sit in.

   ```sh
   good-vibes docs list --type decision
   good-vibes docs for <path>
   ```

   Aim for a handful to a dozen areas. Too few rebuilds one flat bucket; too many scatter the map.

3. Write the proposed list with one line per area and ask a person to approve it:

   | Area | Summary | ADRs |
   |---|---|---|
   | `herdr` | The Herdr desktop app and its panes. | `adr-herdr-panel`, `adr-herdr-board` |

   Say which ADRs move from where, and which area splits and why.

4. Declare the areas in `good-vibes.toml`, one sentence per area:

   ```toml
   [docs.areas.herdr]
   summary = "The Herdr desktop app and its panes."
   ```

   The table name is the slug an ADR carries in `area`, and the summary follows the doc summary rule. Declare a new area
   before moving ADRs into it.

5. Apply the moves. `set` names the ids to move; `rename` moves every ADR in one area:

   ```sh
   good-vibes docs area set herdr adr-herdr-panel adr-herdr-board
   good-vibes docs area rename old-name herdr
   ```

   Both check the area and every id before writing, then rewrite the `area` line and move each ADR into its new area
   folder, fixing the relative links in the moved file and in every doc that linked to it. Renaming onto an area that
   already holds ADRs merges the two. To split an area, declare the new one and `set` the ids that move. Drop the old
   table after a rename.

6. Mark supersession by hand. When a newer ADR's prose says it replaces an older one, set `replaces` on the newer ADR
   with the older ADR id:

   ```yaml
   replaces: [adr-herdr-panel]
   ```

   An ADR is live while no other ADR lists it. Never edit the older ADR to mark it replaced.

7. File the ADRs in area folders:

   ```sh
   good-vibes docs area sync --dry-run
   good-vibes docs area sync
   ```

   `sync` moves each ADR to `docs/decisions/<area>/<slug>.md`, a replaced ADR to `<area>/replaced/`, and an ADR with no
   declared area to `unsorted/`. It rewrites relative links in the docs tree, the changes folder, and root-level
   Markdown, removes a folder a move emptied, and regenerates the maps. This is the migration from a flat decisions
   folder and the repair after a hand move; a second run reports `nothing to move`. `--dry-run` prints the moves and
   writes nothing.

8. Rewrite the maps and check the tree:

   ```sh
   good-vibes docs index
   good-vibes docs lint
   ```

   `docs index` writes the top map and each area map, and deletes an `areas/<name>.txt` left by a removed area. Lint
   reports any remaining `area`, `replaces`, or `area-size` finding.

## Agent flow

The `gv-areas` skill walks the same steps. Ask an agent to reorganize the ADR areas, or run `good-vibes guide areas` to
print its rules. The skill reads the status, reads the ADRs, proposes the list, waits for a person's approval, edits the
config, applies with `docs area set` and `docs area rename`, and finishes with `docs index` and `docs lint`. It touches
only the `area` and `replaces` front matter lines and the file moves those commands make.

## Check your work

```sh
good-vibes docs area
good-vibes docs lint
good-vibes check
```

`docs area` shows no unsorted ids, no undeclared names, and no `over` flag. `docs lint` and `check` pass, and the top
map under `docs/decisions/llms.txt` lists one line per area. See [living docs](../concepts/living-docs.md#the-map) for
how the maps are generated and [configuration](../reference/config.md#adr-areas) for the config keys.
