# Task 2: Refuse newer copies in `update`

## Done

- `update` now inspects the repo's managed copies before writing and refuses when any copy is `newer` than the running
  binary, naming the newer and binary versions and pointing at `--allow-downgrade`.
- Added the `--allow-downgrade` flag and an example to `update --help`; the refusal runs before any file or folder is
  created.
- `edited` and `differs` copies still refresh, because the newer side is unknown or the edit is local.
- Tests cover a `v9.0.0` copy refusing an `v0.1.0` binary, `--allow-downgrade` replacing it, and an edited or non-semver
  stamp not blocking.
- Updated the `update` entry in `docs/reference/commands.md` (including the generated command table) and the "Update an
  existing repo" section of `docs/guides/getting-started.md`.

## Deviations

The commands reference was at its 782-line budget after the new prose, so its `budget.max_lines` rose to 785 and the
budget reason now names the downgrade refusal. The behavior matches the design.

## Open issues

The refusal reports the first `newer` result's stamp. A repo with copies from more than one newer release shows one of
them, which is enough to identify the direction.

## Next-phase notes

- Phase 2 still needs `update` run in this repo so its own copies are stamped; `internal/templates/lint_test.go` pins the
  old notice and must change in the same step.
- `check.Managed` and `implement` can reuse `managed.Inspect` and `Report.WithState` the same way `update` does.

## Commit

feat(update): refuse newer repo copies

An older binary could silently replace skills and instructions written by a newer release, losing that release's text.
Update now checks the stamps first and stops unless --allow-downgrade is passed.
