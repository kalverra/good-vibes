# Design: Put GitHub repo URL and permalink lookup behind the forge provider

## Context

Forge knowledge for PR body links is split over three packages today:

- `internal/gitx/permalink.go`: `Repo.GitHubBaseURL(remote)` reads `git remote get-url`, parses literal `github.com`
  URLs, and resolves SSH host aliases with `ssh -G`. Its only test hook, `resolveSSHHost`, is private to `gitx` and set
  through `export_test.go` `SetSSHHostResolver`. The same file holds `LastCommitWithPath`, a plain git read.
- `internal/cli/prbody.go`: `resolvePRBodyLinksAt` calls `GitHubBaseURL`, falls back to `ghRepoViewURL` (a bare
  `exec.CommandContext("gh", "repo", "view", ...)`), and formats `<base>/blob/<sha>/<path>` inline.
  `prLinkOptions.ghRepoURL` lets internal tests swap the `gh` call, but nothing reaches it from `cli.App`.
- `internal/publish/github.go`: `GitHubProvider` runs every other `gh` call through `ExecFunc`, and
  `NewGitHubProviderWithExec` swaps it in tests. `cli.App.PublishProvider` injects a whole `publish.Provider`.

```mermaid
flowchart TD
  PRB[cli: runPRBody] --> RES[cli: resolvePRBodyLinksAt]
  PUB[cli: renderPRForRevision] --> RES
  RES --> GBU[gitx: GitHubBaseURL]
  GBU --> SSH[ssh -G: private hook only]
  RES --> GHV[cli: ghRepoViewURL: bare gh]
  RES --> FMT[inline blob URL format]
  RES --> LCP[gitx: LastCommitWithPath]
  PUBFLOW[cli: publish flow] --> PROV[publish.Provider]
  PROV --> EXEC[ExecFunc]
  APP[cli.App.PublishProvider] -.->|tests inject| PROV
```

`change-record` lands first. After it, `runPRBody` and `renderPRForRevision` call `change.ReadRecord`, and
`resolvePRBodyLinksAt` takes `change.RecordPaths` instead of `prBodyLinkPaths`. Its body is left for this change.

Constraints:

- `publish` sits below `cli` and must not import `cli` or `config`; `change` must not import `publish`.
- Behavior stays the same: a literal `github.com` remote first, then an SSH alias via `ssh -G`, then `gh repo view`.
  Each external call has a 5 second timeout. `pr` (`requireAbsolute`) returns no links without a GitHub URL. `pr-body`
  falls back to repo-relative paths that exist on disk or at `rev`. Outside a git repo nothing is looked up.
- `publish.provider = ""` disables pushing and PRs, but `pr-body` still resolves GitHub links today. That stays.

## Approach

### Interface

In `internal/publish/provider.go`, a read-only `Links` interface, embedded in `Provider`:

```go
// Links answers read-only questions about where a repo lives on the forge.
type Links interface {
    // RepoURL returns the repo's web base URL (https://github.com/owner/repo).
    // remoteURL is the git remote's configured URL, or "" when the remote is
    // missing. ok is false when no source resolves a URL.
    RepoURL(ctx context.Context, dir, remoteURL string) (base string, ok bool)
    // Permalink returns the web URL of relPath at commit sha under base.
    Permalink(base, sha, relPath string) string
}

type Provider interface {
    Links
    Name() string
    // ...existing methods unchanged
}
```

Because `Links` is embedded, any fake `Provider` must answer link questions too. That closes the half seam the
single-publish test exposed. The interface takes the remote URL, not the remote name, so git reads stay in `gitx` and
the adapter does not shell out to `git`.

### GitHub adapter

`internal/publish/github_links.go` (new) holds the GitHub rules, moved from `gitx/permalink.go` and `cli/prbody.go`:
`parseGitHubRemoteURL`, `parseSSHRemote`, `cleanOwnerRepo`, `parseSSHConfigHostname`, and the `gh repo view` output
check. `GitHubProvider.RepoURL` runs every external command through `p.exec`:

```mermaid
flowchart TD
  START[RepoURL ctx, dir, remoteURL] --> LIT{literal github.com URL?}
  LIT -->|yes| OK[base, true]
  LIT -->|no| SSHP{SSH remote with alias host?}
  SSHP -->|yes, host not starting with -| SSHG[p.exec ssh -G host, 5s]
  SSHG -->|hostname github.com| OK
  SSHG -->|other or error| GH
  SSHP -->|no| GH[p.exec gh repo view --json url -q .url in dir, 5s]
  GH -->|http or https URL with owner path| OK
  GH -->|error or bad output| NO[\"\", false]
```

The `gh` fallback now also runs after an alias that resolves somewhere else. Today `ghRepoViewURL` already runs whenever
`GitHubBaseURL` fails, so the order is unchanged. `Permalink` returns `base + "/blob/" + sha + "/" + relPath`.

`NewGitHubProviderWithExec(fn)` keeps its signature. Fakes now see `ssh` and `gh` calls by `name`.

### gitx

`gitx` keeps only git reads. Add `Repo.RemoteURL(remote string) (string, bool)`, which defaults `remote` to `origin` and
returns `"", false` outside a repo or for a missing remote. Delete `GitHubBaseURL`, the moved parsers,
`resolveSSHHostname`, the `resolveSSHHost` field, and `SetSSHHostResolver`. Move `LastCommitWithPath` into the existing
`history.go` and delete `permalink.go`, since only that function is left in it.

### cli

```mermaid
sequenceDiagram
  participant CMD as cli: pr-body / publish
  participant F as cli: forgeLinks
  participant L as publish.Links
  participant G as gitx.Repo
  CMD->>F: forgeLinks(cfg.Publish)
  F-->>CMD: Links (injected fake, GitHubProvider, or nil)
  CMD->>G: IsRepo, RemoteURL(remote)
  CMD->>L: RepoURL(ctx, dir, remoteURL)
  L-->>CMD: base, ok
  loop each rec.Paths entry
    CMD->>G: LastCommitWithPath(rev, rel)
    CMD->>L: Permalink(base, sha, rel)
  end
```

- `c.forgeLinks(cfg config.PublishConfig) publish.Links` returns the provider from `c.app.PublishProvider` when that is
  set. If the injector errors or returns nil, it returns nil, which means no forge links. Otherwise it returns
  `publish.NewGitHubProvider()` for `""` and `"github"`, which keeps link lookup on when publishing is off.
- The publish flow passes its already-resolved `prov` when it is non-nil, and otherwise `c.forgeLinks`.
- The new signature is
  `resolvePRBodyLinksAt(ctx, links publish.Links, dir, remote, rev string, paths change.RecordPaths, requireAbsolute bool)`.
  A nil `links` or a non-repo `dir` acts as "no GitHub URL". The relative-path fallback is unchanged.
- `renderPRForRevision` takes `links publish.Links`.
- Delete `ghRepoViewURL`, `ghRepoViewTimeout`, `prLinkOptions`, and `resolvePRBodyLinks`.

**Rejected:**

- A separate `App.ForgeLinks` injector beside `App.PublishProvider` gives tests two seams to remember, and missing one
  is exactly today's bug.
- Running `git remote get-url` inside the adapter would put git reads in `publish`.
- A `ctx`-free `RepoURL` would hide the two timeouts from callers.

### Hermetic guard

`internal/cli/testmain_test.go` puts a temp dir at the front of `PATH` before `m.Run`. It holds hostile `gh` and `ssh`
scripts. Each appends its argv to a log file. `gh` prints `https://github.com/hostile/repo`, and `ssh` prints
`hostname github.com`, so any real call changes the output a test checks. After `m.Run`, a non-empty log prints the
calls and exits 1. The guard covers the internal and external test files, since they build into one binary. Tests that
render links without a literal GitHub remote inject a fake `Links`, either through `h.publishProvider` or directly.

## Verification

- `publish` unit tests through `NewGitHubProviderWithExec` with a recording fake:
  - literal HTTPS, `git@github.com:`, and `ssh://` remotes make no exec call;
  - an SSH alias resolving to `github.com` runs one `ssh -G <host>` and no `gh`;
  - an alias resolving elsewhere falls through to `gh`;
  - a host starting with `-` never runs `ssh`;
  - an empty remote URL runs `gh repo view` in `dir`;
  - `gh` failure, empty output, a non-HTTP scheme, and a URL without an owner path each give `ok == false`;
  - a trailing `/` is trimmed;
  - `Permalink` builds the format.

  The parser table tests move from `gitx/permalink_test.go` unchanged.

- `gitx` tests: `RemoteURL` for a named remote, the default `origin`, a missing remote, and a non-repo dir.
  `LastCommitWithPath` tests move with the file.

- cli internal tests for `resolvePRBodyLinksAt` with a fake `Links`:
  - GitHub URL found: absolute links;
  - none found with `requireAbsolute`: empty links;
  - none found without it: relative links that exist on disk and at `rev`;
  - nil `links`;
  - non-repo dir: `RepoURL` is not called.

- The three tests that fail under a resolving `gh` today now inject an offline fake, and so does any test the guard
  flags:
  - `TestPRBodyClosedChangeOfflineWithoutRemote`;
  - `TestRenderPRForRevisionOmitsRelativeLinksWithoutGitHubRemote`;
  - `TestPRSinglePublishReplayCleanupAndRevisionAwareBody`.

- Hostile-PATH guard: `go test ./internal/cli/...` passes, and the hostile `gh` and `ssh` log is empty. To prove the
  guard bites, temporarily restore a bare `exec.Command("gh", ...)` in the link path and see the run fail with the
  logged argv.

- Manual: on a real repo with an SSH alias remote, `good-vibes pr-body <closed-slug>` prints the same permalinks before
  and after.

- The configured `implement.verify` checks (tests, lint, docs lint) pass.

## Risks

- **The default path is wired wrong but the fakes are right.** After this change, CLI tests never touch the real
  `GitHubProvider` link path with `gh`. Adapter tests with a recording `ExecFunc` pin the exact argv and order, and the
  manual alias check covers the rest.
- **`pr-body` loses links when publishing is off.** If `forgeLinks` returns nil for `""`, offline users with a GitHub
  remote get relative paths. A cli test with `publish.provider = ""`, no injector, and a literal `github.com` remote
  asserts absolute links. It runs no exec, so the guard allows it.
- **The guard flakes on a real need for `ssh`.** No cli test pushes over SSH today, since remotes are local paths. If
  one ever does, the guard's log names the call.
- **Merge with `change-record`.** Both edit `cli/prbody.go` and `cli/publish.go`. `depends_on` orders them, and this
  design assumes the `ReadRecord` and `rec.Paths` call shape.

## TODO

### Phase 1: GitHub adapter answers repo URL and permalinks

Complexity: medium (moves parsing rules across packages and must keep the literal, alias, and gh fallback order exact)
Risk: low (pure parsing plus a fake ExecFunc pins every argv; no caller changes yet)

- [x] Add `publish.Links` and implement `GitHubProvider.RepoURL` and `Permalink` through `p.exec`, moving the remote
      parsers and their table tests from `gitx/permalink_test.go`, with adapter tests for every branch in the RepoURL
      flow
- [x] Add `gitx.Repo.RemoteURL` with tests for a named remote, the default `origin`, a missing remote, and a non-repo
      dir

### Phase 2: CLI asks the forge provider for links

Complexity: medium (spans cli, publish, gitx, and the test harness; must keep the two link modes and the publishing-off
lookup) Risk: medium (link output is checked only through fakes once the real gh path leaves cli tests; the adapter
tests and the manual alias check carry the rest)

- [x] Embed `Links` in `publish.Provider`, add `c.forgeLinks`, and switch `resolvePRBodyLinksAt` and
      `renderPRForRevision` to take `publish.Links`. Delete `ghRepoViewURL`, `prLinkOptions`, `gitx.GitHubBaseURL`,
      `resolveSSHHost`, and `SetSSHHostResolver`, and rename `gitx/permalink.go` to `history.go`. Make
      `fakePublishProvider` answer link questions. Add cli tests for both link modes, nil links, a non-repo dir, and
      `publish.provider = ""` with a literal GitHub remote.
- [x] Add the hostile `gh` and `ssh` PATH guard to `internal/cli/testmain_test.go`, and give every test it flags an
      offline fake `Links`, starting with `TestPRBodyClosedChangeOfflineWithoutRemote`,
      `TestRenderPRForRevisionOmitsRelativeLinksWithoutGitHubRemote`, and
      `TestPRSinglePublishReplayCleanupAndRevisionAwareBody`
- [x] Docs: amend `ARCHITECTURE.md` Code map "Entry and flow" so the `publish` line and node say it also answers forge
      link questions (repo URL, permalinks), and check that `docs/reference/commands.md` `pr-body` and
      `docs/concepts/change-lifecycle.md` "Drafting a PR body" still describe the lookup order

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
