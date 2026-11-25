## Done

- The single-publish test sets the fake provider's repo URL and asserts the created PR body carries absolute
  `/blob/<sha>/...` permalinks, so dropping the `publishRuns` links wiring fails the test.
- A new `pr --current` test does the same for `publishCurrentBranch`, proving it passes its provider to the renderer.
- `renderPRForRevision` now takes a `ctx` first parameter, and both publish callbacks pass theirs through to the SSH and
  `gh` link lookups.

## Open issues

None.

## Commit

Wire provider links and cancel PR body lookups

The publish tests now set the fake's repo URL so the PR body proves it takes links from the injected provider. Both
publish callbacks also pass their context down, so cancelling a publish stops the SSH and gh lookups instead of waiting
out their timeouts.
