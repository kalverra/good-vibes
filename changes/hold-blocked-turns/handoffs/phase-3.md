# Phase 3: Phase 3: Retry transient harness failures

## Done

### Task 5: Retry a failed turn that matches `implement.retry.patterns`, has no `Pending`, and did not time out, in both `takeTurn` and `takeTurns`. Save a `retry` hold between tries, back off with doubling, reuse the failed result's session, and append `--- retry n/m ---` to the transcript. Retries spend no verify, round, or no-change budget. Add `implement.retry` to config, and add retries to "Stopping and observing" in `docs/concepts/orchestrated-runs.md` and to `docs/reference/config.md`.

- `takeTurn` retries a failed try when its error text or the last 40 lines of its transcript match
  `implement.retry.patterns`, the role has no pending prompt, the failure is not a call timeout, and tries remain.
- Between tries the lane saves a `retry` hold with `try`, `of`, and the next try time, sleeps the doubled backoff, then
  reuses the failed result's session and appends `--- retry n/m ---` to the same transcript.
- `takeTurns` retries failed reviewers in index order after the batch finishes, before the hold pass, so a reviewer retry
  never delays a sibling and a retry that blocks still reaches the hold path.
- Added `[implement.retry]` (`max_tries`, `backoff`, `patterns`) to config, defaults, duration and pattern validation,
  `config show --origin`, and the generated configuration reference.
- Added retries to "Stopping and observing" in `docs/concepts/orchestrated-runs.md` and tests for matching by error and
  by transcript tail, session reuse, retry markers, the saved hold, non-matching failures, pending prompts, call
  timeouts, spent tries, and reviewer batches.

## Deviations

### Task 5

- The design says the retry matches the error text or transcript tail. The implementation drops the transcript hint's
  path from the error text first: a run id such as `15:04:29` contains `429`, so a short pattern could otherwise retry a
  real failure. The transcript tail and the rest of the error text still match.

## Open issues

### Task 5

- `Hold` records the retry's try and budget but not the pattern that matched. Phase 4 cannot word `<role> hit <pattern>`
  exactly unless it adds a field or words a generic transient failure instead.
- A later try's transcript tail includes the earlier tries' output, so a transient error from an earlier try can keep a
  later real failure retrying within the same try budget.
- `takeTurns` retries reviewers sequentially after the batch and does not run the batch tree guard between tries; the
  batch still resets the worktree once after every retry and hold finishes.
- A crash during a retry pause saves the `retry` hold, but resume clears holds on load, so the failed turn restarts from
  scratch instead of continuing the retry count.

## Next-phase notes

### Task 5

- Phase 4 can read `HoldRetry` with `Try`, `Of`, and `Until`; `Since` is the pause start and `Until` is the next try's
  time. The retry hold saves no blocker, so a view must render it from the hold alone.
- Retry helpers live beside the blocked holds in `turn.go`: `retryable`, `retryAttempt`, `retryWait`, `waitRetry`, and
  `clearHold`. Blocked and question holds still use `holdContext`; retry uses its own timer because its deadline is the
  next try, not a give-up time.
- `openTurnLog` appends the `--- retry n/m ---` marker for any `turnSpec` with `retry > 0`, while a first try truncates
  its log. `matchesRetry` searches `retryTranscriptLines` (40) lines.
- After changing `[implement.retry]` in `defaults.toml`, run `good-vibes docs generate config` and then `rumdl check`.
  Docgen keeps the prose's own line breaks, so wrap a new sentence greedily to 120 characters or the generated-region
  check and the markdown check will fight.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/config/config.go`
- `internal/config/defaults.toml`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/resync.go`
- `internal/orchestrate/retry_internal_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/turn.go`

## Run log

- Mode: 
- Checkpoints: task-5
- Verify: verify passed: gv-fix 300ms, lint 6.8s, markdown 0s, test 1m6.9s, test-runs 1m23.1s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
