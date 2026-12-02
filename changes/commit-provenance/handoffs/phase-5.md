# Phase 5: Phase 5: Follow a squash commit to its task

## Done

### Task 7: Add `--fetch` and `--remote` to `docs why`: when the blamed commit has a PR number, fetch `refs/pull/N/head` into `FETCH_HEAD` only, blame the path over `merge-base..FETCH_HEAD`, match the line by text within 50 lines, and print the task commit's why, `Task`, and design; on any miss or fetch error, say why and print the offline answer. Document the flag in `docs/reference/commands.md`.

- `docs why` gained `--fetch` and `--remote`. When the blamed commit's subject ends in `(#N)`, it fetches
  `refs/pull/N/head` from the remote into `FETCH_HEAD` only, with no branch or remote-tracking ref.
- `gitx.FetchRef` performs the fetch, `gitx.MergeBase` returns the squash's divergence point, and
  `gitx.BlameNear` matches the line by exact text within 50 lines of the squash line and rejects a hit that belongs to
  the merge base or an earlier commit.
- A unique hit is re-read as the task commit, so the answer prints that commit's prose, `Change`, `Task`, `ADR`, and
  `design`, with the same text and JSON shape as the offline answer. JSON adds `fetch` with `pr`, `remote`, `commit`,
  `task`, and a `reason` on a fallback.
- A missing or repeated line, a line that stays on the base, a fetch failure, a merge-base failure, and a commit with
  no pull request number each print a `fetch` line with the reason and then the offline answer.
- Tests cover the fetch happy path over a local bare remote with a shifted base, the one-ref write, the duplicate,
  out-of-window, and fetch-failure fallbacks, no PR number, and the JSON field. `docs/reference/commands.md` documents
  the flags and raises its line budget.

## Deviations

### Task 7

Git blame accepts one revision, not `merge-base..FETCH_HEAD`. The code blames `FETCH_HEAD` and then rejects a hit at
the merge base or an ancestor of it, so only commits in the pull request range can become the answer. The behavior
matches the design; the range check lives after the blame rather than in its argument.

## Open issues

### Task 7

- A successful fetch prints nothing extra in text output; the task commit hash and subject are the visible sign. `--json`
  carries `fetch`.
- `--remote` is ignored without `--fetch`.
- The fetch writes the shared `FETCH_HEAD`, so two `docs why --fetch` runs in one repository at the same time could
  race.

## Next-phase notes

### Task 7

- `gitx.FetchRef` and `gitx.BlameNear` are generic and can serve any future "follow a forge ref" reader.
- `docs why --fetch` relies on the task commit still holding `changes/<slug>/design.md`; a later squash of the run
  branch would need a different design source, which the design already scopes out.
- The generated command table was refreshed with `good-vibes docs generate commands-docs`.

## Files touched

- `docs/reference/commands.md`
- `internal/cli/docs_why.go`
- `internal/cli/docs_why_test.go`
- `internal/gitx/blame.go`
- `internal/gitx/blame_test.go`
- `internal/gitx/gitx.go`
- `internal/gitx/remote.go`
- `internal/gitx/remote_test.go`

## Run log

- Mode: 
- Checkpoints: task-7
- Verify: verify passed: lint 5.4s, markdown 100ms, test 1m52.7s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
