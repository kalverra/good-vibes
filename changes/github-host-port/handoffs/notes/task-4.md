## Done

- `internal/cli/testmain_test.go` puts hostile `gh` and `ssh` scripts first on `PATH`, logs their argv, and fails the
  package when the log is non-empty.
- `TestHostilePathIsFirst` pins that install order and the scripts' executability, so the guard cannot disappear without
  a failure.
- The three previously flagged tests inject offline fakes: `TestPRBodyClosedChangeOfflineWithoutRemote` and
  `TestPRSinglePublishReplayCleanupAndRevisionAwareBody` use `newFakePublishProvider`, and
  `TestRenderPRForRevisionOmitsRelativeLinksWithoutGitHubRemote` uses `fakeLinks`.
- `go test -count=1 ./internal/cli/...` passes with an empty hostile log. A temporary bare `gh repo view` call fails
  the package and prints `gh repo view`, which proves the guard bites.

## Deviations

- Task 3 already landed the guard and the three fakes. This task added the install-order test and verified the guard
  and the fakes end to end rather than rewriting them.

## Open issues

None.

## Next-phase notes

- The guard covers the whole `internal/cli` test binary. Any new test that resolves PR links inside a git repo must
  inject a fake `Links`, even when the remote is not GitHub, because the real provider falls through to `gh repo view`.
- On Windows `installHostilePath` returns early, so `TestHostilePathIsFirst` skips there.

## Commit

Pin the hostile forge path guard in cli tests

The guard only works while its scripts stay ahead of the user's PATH
and the link tests keep their offline fakes. A direct test on the install
order keeps that true before a real gh or ssh call can slip through.
