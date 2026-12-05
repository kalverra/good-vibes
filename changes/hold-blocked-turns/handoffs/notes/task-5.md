## Done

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

- The design says the retry matches the error text or transcript tail. The implementation drops the transcript hint's
  path from the error text first: a run id such as `15:04:29` contains `429`, so a short pattern could otherwise retry a
  real failure. The transcript tail and the rest of the error text still match.

## Open issues

- `Hold` records the retry's try and budget but not the pattern that matched. Phase 4 cannot word `<role> hit <pattern>`
  exactly unless it adds a field or words a generic transient failure instead.
- A later try's transcript tail includes the earlier tries' output, so a transient error from an earlier try can keep a
  later real failure retrying within the same try budget.
- `takeTurns` retries reviewers sequentially after the batch and does not run the batch tree guard between tries; the
  batch still resets the worktree once after every retry and hold finishes.
- A crash during a retry pause saves the `retry` hold, but resume clears holds on load, so the failed turn restarts from
  scratch instead of continuing the retry count.

## Next-phase notes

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

## Commit

feat(orchestrate): retry transient failures

A rate limit or a dropped connection used to stop the whole run on the first failed turn. Retrying a bounded number of
times lets a temporary harness failure clear without spending a round or asking a person to resume.
