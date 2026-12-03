## Commit

Read PR body live links from the remote ref

A feature checkout often has no local default branch, or a stale one, so testing the ADR against the bare branch name missed a merged document or linked a file the remote lacks. Check existence on the remote-tracking ref while still emitting the branch name in the URL.
