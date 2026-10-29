# Design: Choose which run to resume

## Context

`orchestrate.Store` already loads a run by id, but `Start` only uses `Latest`, which sorts runs by `Started`.
`watch.Load` already accepts a run id and rejects one that belongs to a different slug, but the CLI never passes
one. `status` prints `run: <id>`, and stop reasons name the run id, yet the hint only says `--resume`.

The id is stable and readable (`20261028-120000-slug`), so it works as a selector.

## Approach

Store:

- `Runs(slug)` filters `list()` by slug, oldest first.
- `Find(slug, id)` loads one run and checks its slug, wrapping `ErrNoRun` when the id is missing.
- `Load` rejects an id that could leave the runs folder, because ids now come from a flag. `watch` goes through
  `Load`, so this covers both entry points.

Start:

- `Options.RunID`. Start treats it as resume. With an id it loads through `Find`; without one it keeps
  `Latest`.
- A done run is still refused.
- An id that does not exist for the slug fails with the runs that do exist: id, status, and start time. A
  change with no runs keeps the "start with `--mode`" message. A run that belongs to another slug is an error,
  not a silent fallback.

CLI:

- `implement --run <id>` implies resume. It is rejected with an explicit `--mode`, because one starts a run and
  the other continues one. `--print --run` reports that run's position.
- The running and stopped refusals and the blocked-agent stop reason offer `--run <id>` instead of only
  `--resume`.
- `status` prints a copy-pasteable `resume:` command for a stopped run.
- `watch --run <id>` follows a named run, with or without a slug. A slug plus a mismatched id fails through the
  check `watch.Load` already has.

Trade-offs:

- `--resume` stays the default and keeps choosing the newest run, so existing commands keep their meaning.
- No prefix matching. Ids are short and a wrong id prints the candidates.
- No new config. This is a selector, not a policy.

## Risks

- The unfinished guards call `Latest`; changing that would change many behaviors. Only the explicit path uses
  `Find`.
- A flag value reaches filesystem paths. Validate in `Load`, not just in `Find`.
- Hints and errors grow longer, and tests assert their text. Update those assertions in the same phase.
- A named run's worktree may be gone. Resume already fails in `setup` with a clear message; this change does not
  hide that.

## TODO

### Phase 1: Name a run in the store and the loop

- [x] Add `Store.Runs(slug)` and `Store.Find(slug, id)`, and reject unsafe ids in `Load`.
- [x] Add store tests for both: an unknown id, a run from another slug, and the oldest-first order.
- [x] Add `Options.RunID`, treat it as resume, and load through `Find`.
- [x] List the change's runs when the id is unknown, and keep the done refusal.
- [x] Add a Start test: with two runs for one change, naming the older one resumes it.
- [x] Docs: none (no CLI surface yet).

### Phase 2: Offer the choice

- [x] Add `implement --run <id>`: reject it with `--mode`, and make `--print` report the named run.
- [x] Put `--run <id>` in the running, stopped, and blocked-stop hints, and update their assertions.
- [x] Print a resume command for a stopped run in `status`.
- [x] Add `watch --run <id>` and pass it through.
- [x] Add CLI tests for the flag, the conflict, the unknown id, and watch selection.
- [x] Docs: `docs/reference/commands.md`, `docs/concepts/orchestrated-runs.md`, and `docs/guides/herdr.md`.
