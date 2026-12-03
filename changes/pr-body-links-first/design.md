# Design: Put PR body links first and keep them current

## Context

Two seams shape a PR body: `change.RenderPRBody` turns a `Record` and a `PRBodyLinks` value into Markdown, and
`cli.resolvePRBodyLinksAt` fills that value from git and the forge. Today the renderer appends the link line after
Notes, and the resolver turns every path into a commit permalink with `gitx.Repo.LastCommitWithPath`. That helper
returns the revision tip when the file exists there, and otherwise the last commit that still contained it.

`good-vibes pr-body` calls the resolver with `HEAD`, no required absolute links, and no network. The publish renderer
(`renderPRForRevision`) calls it with the pushed branch and `requireAbsolute=true`, because the checkout may sit on
`main` while the change lives on another branch. Both paths share the same resolver, so placement and resolution each
have one owner.

```mermaid
flowchart LR
  REC[change.Record] --> RENDER[RenderPRBody]
  LINKS[PRBodyLinks] --> RENDER
  PATHS[RecordPaths] --> RESOLVE[resolvePRBodyLinksAt]
  REPO[gitx.Repo] --> RESOLVE
  RESOLVE -->|commit SHA| LINKS
  LINKS -->|footer after Notes| RENDER
  RENDER --> OUT["Intent · Changes · Notes · links · trailers"]
```

Constraints:

- `good-vibes pr-body` stays offline. It may read local refs, but it must not query a remote.
- Publish already talks to the remote and the forge, so it may resolve a default branch from the remote.
- `gitx.Repo.ShowAt` resolves paths relative to the project, including a repository subfolder. Use it to tell whether a
  live copy exists rather than joining paths by hand.

## Approach

### Renderer: links lead

`RenderPRBody` seeds its section list with the link line, then appends Intent, Changes, Notes, and the provenance
trailers in that order. `buildPRLinks` returns `[Proposal](…) · [Design](…) · [ADR](…)`, with no leading separator and
no link for an empty field. When all three are empty it returns an empty string, so the section disappears.

```mermaid
flowchart TD
  START[RenderPRBody] --> LINKS{buildPRLinks}
  LINKS -->|non-empty| S1["line: Proposal · Design · ADR"]
  LINKS -->|empty| S2[skip]
  S1 --> INTENT[## Intent]
  S2 --> INTENT
  INTENT --> CHANGES[## Changes]
  CHANGES --> NOTES[## Notes]
  NOTES --> TRAILERS[provenance trailers]
```

### Resolver: live copy first, pinned copy second

`resolvePRBodyLinksAt` computes one `liveRef` before resolving any path:

1. `repo.LocalDefaultBranch(remote)` when the remote HEAD symref is known. This reads a local ref and never touches the
   network.
2. For publish only (`requireAbsolute`), fall back to `repo.DefaultBranch(remote)`. That helper may run
   `git ls-remote --symref`, which publish already tolerates because pushing and opening the PR need the network.
3. Otherwise leave `liveRef` empty.

Each path then resolves in order:

```mermaid
sequenceDiagram
  participant C as caller
  participant R as resolvePRBodyLinksAt
  participant G as gitx.Repo
  participant F as forge Links

  C->>R: paths, rev, requireAbsolute
  R->>G: LocalDefaultBranch(remote)
  alt local default known, or publish
    R->>G: DefaultBranch(remote) when needed
    G-->>R: liveRef
  end
  loop Proposal, Design, ADR
    alt liveRef is set and ShowAt(liveRef, path) exists
      R->>F: Permalink(base, liveRef, path)
      F-->>R: branch URL
    else pinned revision exists
      R->>G: LastCommitWithPath(rev, path)
      G-->>R: SHA
      R->>F: Permalink(base, SHA, path)
      F-->>R: commit URL
    else no forge URL
      R-->>C: repo-relative path when on disk (pr-body only)
    end
  end
  R-->>C: PRBodyLinks
```

A live link is only emitted when the document exists on the live ref, so a fresh PR whose ADR lives only on its own
branch keeps the pinned link instead of shipping a 404. A live branch link follows later edits, including a squash merge
that leaves the original branch commits unreachable. Proposal and Design normally live only in history, so they keep
pinned links and stay readable after the change folder is deleted.

**Rejected options:**

- **Always link to the default branch:** 404s before the document merges, which is exactly when a reviewer needs it.
- **Link to the PR branch:** follows edits during review but 404s after branch deletion and can orphan commits on a
  squash merge.
- **Emit both a live and a pinned link:** two links per document add noise for a case the ordered fallback already
  covers.

## Verification

- Renderer unit tests: links open the body; no link line when all fields are empty; provenance trailers stay last; every
  existing Intent, Changes, and Notes case still passes.
- Resolver unit tests: a document on the default branch gets a branch URL; a document only at `rev` gets a commit URL; a
  missing local default falls back to pinned links for `pr-body`; publish uses the remote default when the local symref
  is absent; relative paths and `requireAbsolute` omissions keep working; a default branch with a slash resolves.
- End-to-end CLI tests with a bare remote: `pr-body` emits the live ADR link when `refs/remotes/origin/HEAD` points at a
  branch that holds the ADR, and pinned Proposal/Design links after the change folder is deleted; `pr` does the same
  through the pushed branch.
- `go test ./...`, `golangci-lint run`, `good-vibes check`, and `good-vibes docs lint` cover the standard checks.

## Risks

- **Local default branch is unset:** `pr-body` keeps pinned links, so it stays correct and offline; publish may spend
  one bounded `ls-remote` before falling back to pinned links as well.
- **Stale local default branch:** a document that exists locally on the default branch but moved on the remote gets a
  live path that 404s until the next fetch. A republish after fetching fixes it.
- **Extra git reads:** `ShowAt` reads each live document to test existence, so rendering does up to three small file
  reads. This is less work than the `git log` calls it precedes.
- **Branch names with slashes:** GitHub accepts a slash in the ref segment of a blob URL, but the resolver should test
  one so a `release/v1` default does not silently fall back.

## TODO

### Phase 1: Lead the PR body with its links

Complexity: low (local renderer change with one clear pattern and no cross-package state)

Risk: low (unit tests and the rendered text catch a wrong order or a duplicated link line)

- [x] Change `RenderPRBody` to prepend the Proposal, Design, and ADR line, make `buildPRLinks` return the bare line
  without a separator, and update the renderer tests for placement, empty links, and the trailing provenance block.
- [x] Update `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` to say the body opens with the links,
  not ends with them.

### Phase 2: Resolve each link to the newest copy

Complexity: medium (link resolution spans local refs, the remote default branch, and the publish and pr-body callers)

Risk: medium (a resolver mistake changes every published PR description, and live links depend on refs that only
integration tests model)

- [x] Add live-ref resolution to `resolvePRBodyLinksAt`: prefer `ShowAt(liveRef, path)` when the local default branch is
  known, fall back to the remote default only for publish, then to `LastCommitWithPath`; add unit tests for live,
  pinned, relative, absolute-missing, and slash-branch cases.
- [x] Add end-to-end `pr-body` and `pr` tests against a bare remote with `refs/remotes/origin/HEAD` set, covering a live
  ADR link and pinned Proposal and Design links after close, then update the permalink wording in
  `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
