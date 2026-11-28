# Design: Offer the lineups a person actually uses

## Context

`orchestrate.ResolvePairs` builds the start screen's pair list in a fixed order: flag, profile, `rating_pairs`, history,
then `SuggestPairs`. `StartPlan` turns each result into a choice and opens on the first pair when `pairOpens` allows it.
Every step is pure over `PairInput`, so the whole rule is testable without a terminal.

Three limits in that code cause the bug:

- `lastUsedPair` reads only `Run.Pair`, which exists on 2 of 83 local runs. `Run.Roster`, `Run.Final`, and `Run.Roles`
  hold the lineup of every run and are ignored.
- `lastUsedPair` stops at the first run whose `Pair.Rating` equals the change's rating, so history is at most one entry.
  The saved record is the only place a run keeps its rating, so a run with no pair has none.
- `pairInstalled` checks only that a harness is installed. `PairInput.Installed` is a `map[string]bool`, so the model is
  never checked.

`tui.Catalog` already holds what a model check needs: `harnessChecks()` builds `PairHarness` (installed flag and model
list) for the warning rules, and `Catalog.ModelFor` resolves a tier to its exact model. Both stay in `tui`;
`orchestrate` receives their results through `PairInput`, as it does today for `Candidates`.

```mermaid
flowchart TD
  STORE[Store.List: every run] --> LAST[lastUsedPair:<br/>Run.Pair only, one result]
  INST["PairInput.Installed<br/>harness names only"] --> LAST
  LAST --> RES[ResolvePairs]
  CAND[Candidates] --> SUG[SuggestPairs: up to 3] --> RES
  CFG[flag, profile, rating_pairs] --> RES
  RES --> PLAN[PlanStart: pair choices]
  PLAN -->|pairOpens: first pair| OPEN[initial choice]
```

## Approach

### Derive a lineup from any run

A new pure function reads one saved run and returns the lineup it ran, or nothing when the run has no single lineup. It
is the only place that knows the old and new run shapes.

```mermaid
flowchart TD
  RUN[saved run] --> P{Pair record?}
  P -->|yes| USEPAIR[worker and reviewers from the record]
  P -->|no| W{roster workers}
  W -->|empty| RW[worker from Roles]
  W -->|all equal| RO[that worker]
  W -->|mixed| SKIP[no lineup: skip the run]
  RW --> R
  RO --> R{Final saved?}
  R -->|yes| FR[reviewers from Final]
  R -->|no| RR[reviewers from the first roster phase, else Roles]
  USEPAIR --> OUT[lineup]
  FR --> OUT
  RR --> OUT
  OUT --> E{worker harness set?}
  E -->|no| SKIP
```

The saved pair wins because a person chose it as one unit. Without one, the final gate's reviewers are the ones that ran
at change cadence, which is almost every run here; a phase reviewer often never ran. `Final` is nil on older runs, so
those fall back to the roster's reviewers. A run with a mixed roster has no single lineup to offer and is skipped.

### Rank by use

```go
// usedLineup is one distinct lineup and how the person has used it.
type usedLineup struct {
	record    PairRecord // newest spelling, newest saved name
	count     int
	newest    string // Run.Started of the newest run
	ratingHit bool   // some run saved a pair with the change's rating
}
```

`usedPairs(in, rating)` takes the newest `historyWindow` runs (50), derives each lineup, groups equal lineups, and sorts
by `count` descending, then `ratingHit`, then `newest`. It keeps the first `usedLimit` (3). Each result is a
`PairRecord` with `Source: PairSourceHistory`, the change's rating, the newest saved name, and a `Reason` such as
`ran in 23 of the last 50 runs`, which the header already shows for a suggestion.

The window makes a lineup fade when a person stops using it. The rating is a tie-break only; the proposal's goal is that
a lineup trusted at one rating is a better guess at another than an untried model. `ratingHit` is known only for runs
that saved a pair, so for the rest the newest run breaks the tie.

Every run counts, whatever its status. Starting a lineup is the signal; a stopped run still shows what a person chose.
`ResolvePairs` calls `usedPairs` only when `Brief` is non-nil, the same guard suggestions use, because a nil brief means
flags pinned the lineup. The old `rating != ""` guard goes away.

### Availability and equal spellings

```mermaid
flowchart LR
  CAT[tui.Catalog] -->|PairHarnesses| IN[PairInput.Harnesses]
  CAT -->|ModelFor| RES[PairInput.Resolve]
  IN --> A{lineup available?}
  RES --> K[group key]
  K --> A
  A -->|harness not installed| DROP[drop]
  A -->|model not in the harness list| DROP
  A -->|never probed, or no list| KEEP[keep]
  A -->|otherwise| KEEP
```

`PairInput.Installed` becomes `PairInput.Harnesses map[string]PairHarness`, the shape `PairWarningInput` already uses.
`PlanStart` and `StartInput` pass it through, and `tui.Catalog.harnessChecks` is exported as `PairHarnesses`. A role is
unavailable when its harness was probed and is not installed, or when it names an exact model, the harness has a
non-empty list, and the model is not in it. A harness absent from the map was never probed, so its roles stay, the same
rule the warnings follow.

`PairInput.Resolve func(Role) string` returns a role's exact model (`Catalog.ModelFor`). The group key uses it, so a run
that spelled `opencode:mid` and a run that spelled the model `mid` maps to count as one lineup. The offered record keeps
the newest run's spelling, so a tier stays a tier. A nil `Resolve` uses the role as saved. The availability check also
uses the resolved model for a tier role.

### Suggestions become a tail

`SuggestPairs` is unchanged. `ResolvePairs` adds its results after the used lineups, and `add` already collapses a
suggestion that repeats one. When any used lineup exists, only the first `suggestTail` (2) suggestions are added; with
none, all of them are. `pairOpens` is unchanged: a config pair still opens first, and otherwise the first resolved pair
opens, which is now the most used lineup whenever one exists.

### Label

`PairSourceLabel` returns `used` for `PairSourceHistory`. The saved `source` value stays `history` so a saved state file
still reads. A choice reads `Pair · <name> · used`.

### Rejected

- **Count in a new history file.** Run state already holds every lineup, and a second copy can drift from it.
- **Resolve tiers to models for display too.** A person who picks `mid` wants whatever `mid` means next time. Only the
  group key resolves.
- **Weigh counts by age.** A fixed window of the newest runs is easier to explain and to test.
- **Let history outrank config.** Config is deliberate. The proposal keeps its place.

## Verification

Run `go test ./...` and the repo's lint and docs checks (`good-vibes docs lint`, `good-vibes check pair-history`).

Behavior checks, all against `ResolvePairs` and `PlanStart` with a real `Store` on a temp dir:

- **The bug itself.** Store 23 runs of DeepSeek + Sonnet with no pair record, 6 of DeepSeek + Opus, and one newest run
  of another lineup. With catalog candidates that rank an unused model cheapest, the first pair is DeepSeek + Sonnet
  with source `history`, and the plan's initial choice is that pair.
- **Old shapes.** A run with `Pair` nil, `Final` nil, and a roster; a run with an empty roster and only `Roles`; a run
  with `Final.Reviewers` empty; a mixed roster (skipped); a run with no worker harness (skipped).
- **One-off.** A single newest run of a new lineup ranks below a lineup used five times.
- **Ties.** Equal counts: the lineup with a matching saved rating wins, then the newest.
- **Window.** A lineup used 40 times only in runs older than the window does not appear.
- **Limits.** Five used lineups yield three; suggestions yield two after them; no used lineups yield all three
  suggestions.
- **Availability.** A lineup is dropped when its harness is not installed, and when its exact model is absent from a
  non-empty list. It stays for a harness never probed and for a harness with an empty list.
- **Spellings.** `opencode:mid` runs and exact-model runs for the model `mid` maps to group into one count.
- **Order.** A config pair stays first; a flag or profile pair is unchanged; a nil brief adds neither history nor
  suggestions.
- **Label.** The screen and `--print` show `Pair · <name> · used`; a saved state with `source: history` still loads.

End to end, in this repo after the change: run `good-vibes implement pair-history --print` and confirm the first pair is
DeepSeek V4.1 Flash with Sonnet 5.5, labeled `used`, with its reason line.

## Risks

- **A stale habit dominates.** A lineup used often a month ago still wins inside the 50-run window. The window and the
  visible reason line (`ran in N of the last 50 runs`) let a person see why; the follow-up to pin or clear a lineup is
  the real fix.
- **A tier remap regroups old runs.** If `mid` now maps to another model, past `mid` runs count toward the new model.
  This matches what `mid` means today. Tests pin the behavior.
- **A suggestion feeds itself.** A suggested pair that starts once becomes history. The count and the window keep one
  start from outranking a habit.
- **Old run shapes.** An unforeseen saved shape yields no lineup and is skipped, never an error. A skip count in a test
  helper makes a silent regression visible.
- **A config pair still wins.** A person with `rating_pairs` for one rating sees that pair first for it, and history for
  the others. That is the intended order, and the docs say so.
- **Cost.** `Store.List` already loads every run at each start. Window slicing happens after the load, so cost does not
  grow.

## TODO

### Phase 1: Offer the lineups from run history

Complexity: medium (reads several saved run shapes, adds a ranking rule, and changes the resolve order and opening
choice)

Risk: low (a pure function over a temp-dir store, and a wrong default shows on the start screen before a run spends
anything)

- [x] Derive a lineup from any saved run, group equal lineups, and offer up to three ranked by use as `used` pairs ahead
      of suggestions, replacing `lastUsedPair`. Cover the old run shapes, ties, the window, and the nil brief. The
      `PairSourceLabel` text changes from `last used` to `used`, and the GLOSSARY.md **Pair** and **Start plan** entries
      change `last used` to `used`, amending the glossary as the proposal declares.
- [x] Add only the first two suggestions after used lineups, and all three when none exist. Test that the plan opens on
      the most used lineup when no flag, profile, or config pair applies.
- [x] Docs: update `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, and the `source` row in
      `docs/reference/run-state.md` to describe used lineups, the window, and the label.

### Phase 2: Keep the offer true to this machine

Complexity: medium (touches `orchestrate`, `tui`, and `cli` seams and replaces a map type that several callers pass)

Risk: low (compiler and unit tests catch the type change, and a wrong drop only hides a lineup the person can still edit
by hand)

- [x] Replace `PairInput.Installed` with `Harnesses map[string]PairHarness` end to end (`StartInput`, `cli`, and an
      exported `Catalog.PairHarnesses`), and drop a used lineup whose harness is not installed or whose exact model is
      missing from a non-empty list.
- [x] Add `PairInput.Resolve`, wired from `Catalog.ModelFor`, so tier and exact-model spellings of one model count as
      one lineup, and the availability check reads the resolved model.
- [x] Docs: note in `docs/concepts/orchestrated-runs.md` that a used lineup is offered only while its harness and model
      are available.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
