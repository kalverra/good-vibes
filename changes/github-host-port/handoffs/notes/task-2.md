# Task 2 handoff

## Done

- Added `gitx.Repo.RemoteURL(remote)`, which defaults an empty remote to `origin` and returns `"", false` outside a
  repo, for a missing remote, or for an empty URL.
- `GitHubBaseURL` now reads its remote URL through `RemoteURL` instead of running `git remote get-url` itself.
- Added `TestRemoteURL` covering a named remote, the default `origin`, a missing remote, and a non-repo dir.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can delete `GitHubBaseURL` and the parsers without touching `RemoteURL`; it has no forge knowledge.
- `RemoteURL` is the only git read the CLI needs before calling `publish.Links.RepoURL`.

## Commit

Add gitx RemoteURL for the configured remote

The CLI needs the raw remote URL before asking the forge provider, so gitx exposes the read it already performs with a
clear contract for a missing remote or a non-repo directory.
