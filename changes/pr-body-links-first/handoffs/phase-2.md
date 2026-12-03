# Phase 2: Phase 2: Resolve each link to the newest copy

## Done

### Task 3: Add live-ref resolution to `resolvePRBodyLinksAt`: prefer `ShowAt(liveRef, path)` when the local default branch is known, fall back to the remote default only for publish, then to `LastCommitWithPath`; add unit tests for live, pinned, relative, absolute-missing, and slash-branch cases.

- `resolvePRBodyLinksAt` now resolves one live ref: the locally cached default branch for both `pr-body` and publish, falling back to the remote default only when publishing.
- Each document links to its live branch copy when that copy exists, then to its pinned commit, then to the existing relative-path fallback.
- Added tests for a live ADR with pinned proposal and design, pinned links with no local default, the publish-only remote fallback, a slash default branch, and an absolute path missing everywhere.
- Updated `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` to describe live-first resolution and the offline-only default branch read.

### Task 4: Add end-to-end `pr-body` and `pr` tests against a bare remote with `refs/remotes/origin/HEAD` set, covering a live ADR link and pinned Proposal and Design links after close, then update the permalink wording in `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md`.

- Added an end-to-end `pr-body` test on a bare remote with `refs/remotes/origin/HEAD` set: the ADR links to the live `main` copy, while Proposal and Design keep pinned commits after close deletes the change folder.
- Added an end-to-end `pr` test that lands a closed change on the default branch and proves the published body uses the same live ADR link and pinned Proposal and Design links through the pushed branch.
- Rewrote the remaining permalink wording in `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` to use live and pinned links.

## Deviations

None.

## Open issues

### Task 3

- A stale local default branch can point at a live path that no longer exists on the remote until the next fetch, as the design's risks note.

### Task 4

- The `pr` test publishes a branch that has already merged into the default branch, so it models a republish after landing rather than a first publish. That is the only way the ADR has a live copy while the branch is still available to render from.

## Next-phase notes

### Task 3

- Publish tests now cache `refs/remotes/origin/HEAD` so the fabricated GitHub remote never triggers `ls-remote`.
- Proposal and Design normally stay pinned because `done` deletes them; only the ADR usually gets a live link.

### Task 4

- `setOriginsDefaultBranch` in `internal/cli/prbody_test.go` caches the local remote HEAD for both new tests, so neither touches the network for default-branch detection.
- The doc paragraph in `docs/reference/commands.md` sits at its 120-column reflow and the file's line budget, so keep changes there compact.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/reference/commands.md`
- `internal/cli/prbody.go`
- `internal/cli/prbody_internal_test.go`
- `internal/cli/prbody_test.go`
- `internal/cli/publish_internal_test.go`
- `internal/cli/publish_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 1.5s, markdown 100ms, test 2m14.7s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
