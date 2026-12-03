## Done

- `resolvePRBodyLinksAt` now resolves one live ref: the locally cached default branch for both `pr-body` and publish, falling back to the remote default only when publishing.
- Each document links to its live branch copy when that copy exists, then to its pinned commit, then to the existing relative-path fallback.
- Added tests for a live ADR with pinned proposal and design, pinned links with no local default, the publish-only remote fallback, a slash default branch, and an absolute path missing everywhere.
- Updated `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` to describe live-first resolution and the offline-only default branch read.

## Deviations

None.

## Open issues

- A stale local default branch can point at a live path that no longer exists on the remote until the next fetch, as the design's risks note.

## Next-phase notes

- Publish tests now cache `refs/remotes/origin/HEAD` so the fabricated GitHub remote never triggers `ls-remote`.
- Proposal and Design normally stay pinned because `done` deletes them; only the ADR usually gets a live link.

## Commit

Resolve PR body links to live copies

A link to the default branch follows later edits and survives a squash merge, while a file that exists only in history keeps its pinned permalink. pr-body reads only the cached remote HEAD, and publish may ask the remote because it already needs the network.
