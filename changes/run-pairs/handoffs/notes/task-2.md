# Task 2: Resolve pairs, add `--pair`, and save the pair with the run

## Done

- Added `orchestrate.ResolvePair` with `flag`, `profile`, and `config` sources. The flag wins, then `implement.pair`,
  then `implement.rating_pairs` for the change's pair rating. `PairRecord` keeps the name, worker, reviewers, rating,
  and source.
- `PlanStart` now uses the resolved pair for the run roles and roster. A config pair keeps the `by rating` choice; a
  flag or profile pair adds a `pair <name>` choice and opens on it. `StartChoice` exposes `Pair` so the start screen
  carries it into the selection.
- Added `implement --pair <name>`. It implies an orchestrated run, rejects `--style session`, resumes, and explicit
  `--worker` / `--reviewer` / `--no-reviewers` flags.
- Runs save `pair` in `state.json`. A run-wide edit on the start screen replaces it with the edited worker and
  reviewers, an empty name, and `source: edited`; a single-phase edit leaves it alone.
- `--print` and `status` print `pair <name> (from <source>)` or `pair edited`. Updated `docs/reference/run-state.md` and
  `docs/reference/commands.md`.

## Deviations

- `implement.pair` is read from the merged config, matching Task 1's note. A project-level `implement.pair` therefore
  reports `from profile`, because the design treats that key as a profile setting. The rating source remains `config`.
- Flag and profile pairs get a `pair <name>` choice before the plain orchestrated choice. Phase 2 replaces these labels
  with the `Pair · …` choices and header source line.

## Open issues

- Phase 2 should read the same `PairRecord.Source` values, add `history` and `suggested`, and move the pair choice
  labels and header rendering to the designed form.
- A pair sourced from a profile currently adds a second choice beside that profile's own choice in the start screen.
  Phase 2 should collapse them when it lists resolved pairs.

## Next-phase notes

- `PairInput` is the seam for history and suggestions; extend it with the store and candidates rather than changing
  `PlanStart`'s call shape again.
- `Draft.SetAll` marks a new run's pair as edited. Resume drafts deliberately leave `Pair` alone.
- `PairRecord.Clone` is the copy used by state, options, and drafts; keep it when adding fields.

## Commit

Add pair resolution and the --pair flag

A run can start from one named worker-and-reviewer pair, so the start screen, `--print`, and `status` can say which pair
ran and where it came from. Saving the pair lets a later history feature reuse a person's choice.
