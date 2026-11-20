# Task 6 Notes

## Done

- Extended `Repo.GitHubBaseURL` in `internal/gitx/permalink.go` to parse SCP-style and `ssh://` remotes with non-literal hosts and resolve them locally via `ssh -G <host>`, returning `https://github.com/<owner>/<repo>` when the resolved `hostname` is `github.com`.
- Added an unexported `resolveSSHHost` field on `Repo` (`internal/gitx/gitx.go`) and `Repo.SetSSHHostResolver` (`internal/gitx/export_test.go`) for parallel-safe unit test injection.
- Updated `Repo.LastCommitWithPath` in `internal/gitx/permalink.go` to use `--diff-filter=d` instead of `--diff-filter=AM`.
- Added unit tests in `internal/gitx/permalink_test.go` covering SSH alias resolution (SCP-style, `ssh://`, case-insensitive `github.com`, non-GitHub host, lookup failure, and fast-path skip) and renamed-then-deleted file history.

## Deviations

None.

## Open issues

None.

## Next-phase notes

The remaining Phase 3 tasks in `internal/cli/prbody.go` and `internal/cli/publish.go` can now rely on `Repo.GitHubBaseURL` for SSH host aliases and `Repo.LastCommitWithPath` for renamed-then-deleted files, and add the `gh repo view` fallback and `requireAbsolute` link policy.

## Commit

Resolve SSH host aliases in GitHubBaseURL

SSH host aliases in ~/.ssh/config previously caused GitHubBaseURL to fail and LastCommitWithPath missed renamed-then-deleted files because of --diff-filter=AM. Resolving aliases locally via ssh -G and excluding only deletions with --diff-filter=d keeps GitHub permalinks accurate across custom SSH configurations and file renames.
