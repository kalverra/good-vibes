# Task 1 handoff

## Done

- Added `gate.LogCheck` and `gate.ParseLog` in `internal/gate/log.go`, beside `Result.Log`.
- `ParseLog` returns each check's name, status, duration, and reuse note. It reads only the writer's strict header shape inside `## Checks`, so output headings and logs from before the header format yield no checks rather than an error. A header with an unreadable duration returns an error.
- Added `internal/gate/log_test.go`: a round trip over passed, failed, skipped, and reused checks, the `0s`, `4.1s`, and `1m3s` duration spellings, ignored output headings, a legacy log, an empty gate, and a bad duration.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- A reused check parses with `Duration` zero and a non-empty `Reuse` note. That keeps a gate's verify time honest: the check did not run this time. Count reuse by `Reuse != ""`.
- `ParseLog` returns no checks for a log written before the `### <check> (<status>, <duration>)` header format; treat that as missing timing, not a corrupt file.

## Commit

Add gate.ParseLog for verify logs

The verify log is the only record of per-check timing, but nothing read it back. ParseLog lets analysis recover each check's status, duration, and reuse note from what Result.Log writes.
