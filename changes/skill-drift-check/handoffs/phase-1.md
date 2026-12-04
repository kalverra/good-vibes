# Phase 1: Phase 1: Stamp the copies good-vibes writes

## Done

### Task 1: Add `internal/managed` with `Copies`, `Stamp`, and `Inspect`. Have `init` and `update` write stamped skills and a stamped `AGENTS.md` notice, restamping only when the body changes. Docs: add the **Managed copy** term to `GLOSSARY.md`, and describe the stamp in `docs/guides/agent-access.md`.

- Added `internal/managed` with `Copies`, `Stamp`, `Body`, and `Inspect`, plus `Copy`, `Kind`, `State`, `Result`, and
  `Report`. Inspect compares the body first and reads the stamp only for a differing body.
- `init` and `update` now render through `managed.Copies` and `managed.Stamp`, writing a stamped comment after each
  skill's front matter and a versioned managed notice in the `AGENTS.md` block.
- `update` leaves a copy alone when its unstamped body already matches, so a release whose text did not change does not
  rewrite a stamp.
- Tests cover current, missing, older, newer, edited, differs, pseudo-version, symlinked and copied harness folders, the
  init/Inspect round trip, and the unstamped-but-equal update case.
- Documented the **Managed copy** term in `GLOSSARY.md` and the stamp behavior in `docs/guides/agent-access.md`.

### Task 2: Make `update` refuse when any copy is newer than the binary, with `--allow-downgrade` to override. Docs: update the `update` entry in `docs/reference/commands.md` and the "Update an existing repo" section of `docs/guides/getting-started.md`.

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

### Task 1

The design's exported surface grew: `managed.Body` compares a repo copy with `Want` without a stamp, and the
`AgentsFile`/block marker constants moved into `managed` so `cli` and `Inspect` share one definition. The `AGENTS.md`
`Want` is the rendered instructions without the notice; `Stamp` prepends the versioned notice, which keeps the notice
as the block's stamp.

### Task 2

The commands reference was at its 782-line budget after the new prose, so its `budget.max_lines` rose to 785 and the
budget reason now names the downgrade refusal. The behavior matches the design.

## Open issues

### Task 1

- This repo's own `AGENTS.md` still carries the old notice that names `good-vibes init`. Phase 2 runs `update` here,
  and `internal/templates/lint_test.go` pins that old notice, so it must be updated in the same change.
- The proposal's status changed to `implementing` before this turn. That edit was not part of this task.

### Task 2

The refusal reports the first `newer` result's stamp. A repo with copies from more than one newer release shows one of
them, which is enough to identify the direction.

## Next-phase notes

### Task 1

- `update` refusal can use `managed.Inspect(dir, version).WithState(managed.Newer)`; each result carries `Stamp` and the
  report carries `BinaryVersion` for the message.
- `check.Managed` and `implement` can group results by `State` and use `Result.Copy.Path` for the first path.
- When running `update` in this repo, update the `notice` constant in `internal/templates/lint_test.go` to the versioned
  notice, or that test will fail.

### Task 2

- Phase 2 still needs `update` run in this repo so its own copies are stamped; `internal/templates/lint_test.go` pins the
  old notice and must change in the same step.
- `check.Managed` and `implement` can reuse `managed.Inspect` and `Report.WithState` the same way `update` does.

## Files touched

- `GLOSSARY.md`
- `docs/decisions/review/keep-review-rounds.md`
- `docs/guides/agent-access.md`
- `docs/guides/getting-started.md`
- `docs/reference/commands.md`
- `internal/cli/guide_test.go`
- `internal/cli/init.go`
- `internal/cli/update_test.go`
- `internal/managed/managed.go`
- `internal/managed/managed_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 500ms, lint 2.5s, markdown 100ms, test 1m32.3s, test-runs 1m43.4s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
