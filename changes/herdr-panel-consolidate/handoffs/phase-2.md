# Handoff: Phase 2 — Feed telemetry rollups and per-lane review verdicts

## Done

- `watch.Load` now resolves a per-lane review:
  - Added `Lane.Review *Review` to `internal/watch`.
  - `loadLaneReview` finds the newest `review-p<phase>-*.md` or `handoff-p<phase>-*.md` file for the lane's phase.
    The phase prefix includes the trailing hyphen, so phase 1 cannot match phase 11.
  - Verdict parsing moved into `parseReview`, shared by the run-wide and per-lane paths. A broken file still sets
    `Broken` instead of failing the load.
  - The run-wide `Snapshot.Review` still picks the newest review file overall.
- The feed now carries telemetry at every level:
  - Added `feed.Usage` with active seconds, cost, `has_cost`, and input/output/cache-read tokens.
  - `Run.Usage` sums landed `run.Checkpoints`, unlanded lane checkpoints, and open `InFlight` windows. Landed lane
    source checkpoints are skipped because they are already folded into the run.
  - `Phase.Usage` sums checkpoints for that phase plus that phase's in-flight window.
  - `Lane.Usage` sums the lane's own checkpoints plus its open window. A landed lane's own checkpoints produce the same
    total as the landed phase checkpoint.
  - `Role.Usage` is attached on `Run.Roles` (run-wide by role name), `Phase.Roles` (phase-scoped), and `Lane.Roles`
    (lane-scoped).
  - Added `Phase.Roles` and `Lane.Roles`, since those fields did not exist. They carry the lineup with usage attached.
  - Added `Lane.Review`, converted from `watch.Lane.Review`.
  - `Run.CostUSD` and `ElapsedSeconds` stay in place for backward compatibility.
- Tests and fixtures:
  - Enriched `running-change/state.json` with checkpoint tokens, role splits, and an `in_flight` window; enriched
    `done-change/state.json` with a landed checkpoint's tokens and roles; kept `stopped-change` without roles to cover
    the old-run fallback.
  - Added `handoff-p3-r1-1.md` so phase 3's lane resolves a handoff review.
  - Added `TestBuildTelemetryRollups` covering run, phase, lane, role, landed-checkpoint, in-flight, and missing-roles
    cases, plus both review file patterns.
  - Pinned fixture run-file mod times so `newest` resolves deterministically and the golden stays stable.
  - Regenerated `document.golden.json`.

## Deviations

- `Phase.Roles` and `Lane.Roles` did not exist. The design said to populate them, so both fields were added as
  `json:"roles"` arrays, matching `Run.Roles`.
- Team markers are applied only to phases that actually run as lanes in the current group. While a group is active, an
  earlier sequential phase would otherwise have been tagged `p<phase>` even though it never had a lane. The feed now uses
  `laneTeam`, which returns a team only for a phase present in `run.Group.Lanes`.
- `Run.Roles` usage follows the design's wording literally: it is the run-wide total for that role name across all
  phases. In a parallel run, two `worker` entries (one per lane) therefore show the same combined worker total. See the
  open issues; the panel should use lane or phase roles for per-agent telemetry.
- `Run.Usage` includes in-flight spend, while the backward-compatible `Run.CostUSD` still only sums checkpointed spend.
  During an open task the two can differ; `Run.Usage` is the live number.
- Fixture tests pin every run file to one mod time. Without it, `newest` depended on copy-order timestamps and the golden
  was not stable.
- `TestBuildOneChangeAndBadSlug` was reduced to structural lane checks because telemetry assertions moved to the
  dedicated rollup test.

## Open issues

- `Run.Roles` usage is global by role name. For parallel runs, use `Lane.Roles` or `Phase.Roles` when the panel needs a
  specific agent slot's numbers; `Run.Roles` is only suitable for a sequential run or a run-wide role summary.
- `Run.Usage.CostUSD` can exceed `Run.CostUSD` while a task is open, because `CostUSD` remains checkpoint-only.
- `Phase.Usage` and `Lane.Usage` are nullable and are omitted from JSON when every field is zero. `Run.Usage` is always
  present, with zeros for a run that has no usage.
- A role entry has `usage: null` when its phase has no roles map (older runs) or when only some roles reported usage.
  Phase 3 must render telemetry only when `usage` is non-null.
- `Role.Usage.DurationSeconds` truncates sub-second role time. A role with less than one second and no tokens or cost
  reports no usage.
- Review entries carry the absolute file path in `file` and a verdict word (`approve` or `changes`), not a boolean.
- The run-wide `Run.Review` is still the newest review file overall. In a parallel run it is not tied to a specific
  lane; lane reviews are the authoritative per-phase verdicts.
- Content changes to `docs/guides/herdr.md` and `docs/concepts/orchestrated-runs.md` are still pending; both are stale
  against the new feed fields.

## Files touched

- `internal/watch/watch.go`
- `internal/watch/watch_test.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/state.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/handoff-p3-r1-1.md` (new)
- `internal/feed/testdata/project/good-vibes-runs/20261102-110000-done-change/state.json`

## Next-phase notes

- Feed JSON shape for the panel:
  - `run.usage` (always present) and `run.roles[].usage`.
  - `change.phases[].usage` and `change.phases[].roles[].usage`.
  - `run.lanes[].usage`, `run.lanes[].review`, and `run.lanes[].roles[].usage`.
- `review` fields are `reviewer`, `verdict`, `blockers`, `nits`, and `file` (absolute path). Open `file` in the document
  viewer.
- Use `run.usage.duration_seconds` for active time and `run.elapsed_seconds` for the muted wall-clock comparison. They
  measure different things.
- Token totals: input includes cache-read tokens; cache-read is a subset, not an addition. Show input/output separately
  or sum input+output, never add cache-read again.
- Prefer lane or phase roles for agent pills; `run.roles` repeats the run-wide total per role name across lanes.
- `Run.Usage` is a value, while phase, lane, and role usage are pointers that may be null. Treat null as zero.

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: passed
- Rounds used: 1 of 2
