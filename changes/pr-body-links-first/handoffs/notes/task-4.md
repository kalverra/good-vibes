## Done

- Added an end-to-end `pr-body` test on a bare remote with `refs/remotes/origin/HEAD` set: the ADR links to the live `main` copy, while Proposal and Design keep pinned commits after close deletes the change folder.
- Added an end-to-end `pr` test that lands a closed change on the default branch and proves the published body uses the same live ADR link and pinned Proposal and Design links through the pushed branch.
- Rewrote the remaining permalink wording in `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` to use live and pinned links.

## Deviations

None.

## Open issues

- The `pr` test publishes a branch that has already merged into the default branch, so it models a republish after landing rather than a first publish. That is the only way the ADR has a live copy while the branch is still available to render from.

## Next-phase notes

- `setOriginsDefaultBranch` in `internal/cli/prbody_test.go` caches the local remote HEAD for both new tests, so neither touches the network for default-branch detection.
- The doc paragraph in `docs/reference/commands.md` sits at its 120-column reflow and the file's line budget, so keep changes there compact.

## Commit

Cover live PR body links end to end

End-to-end tests now prove the live ADR link and pinned Proposal and Design links survive close against a bare remote, so link resolution is covered outside unit tests. The docs call the historical links pinned rather than permalinks, matching the live-first resolver.
