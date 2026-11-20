# Close-out

## Overview

```mermaid
flowchart LR
  PROP[proposal.md Decision] -.->|informs| CLOSE[closeout.md ## Overview]
  CLOSE -->|validated: mermaid fence| DONE[good-vibes done]
  DONE -->|keeps touched front matter| ADR[docs/decisions/slug.md]
  ADR -->|prefer Overview, drop Touched areas| PRBODY[RenderPRBody]
  GITX[gitx: ssh -G + diff-filter=d] --> CLI[cli: gh repo view fallback]
  CLI -->|requireAbsolute on publish| PRBODY
```

## Consequences

Easier:

- **Reviewing PRs:** PR descriptions now lead `## Changes` with a post-implementation Mermaid diagram from `## Overview`, omit `"Touched areas"`, avoid repeating `<summary>` text inside `<details>`, and route both bold and plain-text `Harder:` and `Revisit:` bullets into `## Notes`.
- **Publishing from SSH-aliased remotes:** `GitHubBaseURL` resolves SSH host aliases via `ssh -G`, and `resolvePRBodyLinksAt` falls back to `gh repo view --json url` so `Docs:` permalinks work without rewriting git remotes.

Harder:

- **Closing a change:** Every `closeout.md` must now start with `## Overview` containing a `mermaid` fence, so manual close-outs and custom `implement.prompts.closeout` overrides fail validation until updated.

Revisit:

- **Forge and enterprise host support:** `GitHubBaseURL` still matches only `github.com`, and `good-vibes pr` omits `Docs:` completely when neither `ssh -G` nor `gh repo view` resolves a GitHub URL.

## Alternatives considered

- **Enforcing Mermaid diagrams in `proposal.md` instead of `closeout.md`:** Proposal diagrams capture pre-implementation intent and can go stale. Requiring the diagram at close-out reflects what actually shipped and reuses the existing close-out turn.
- **Removing `touched` from ADR front matter:** `good-vibes docs for` depends on `touched` for fast offline ADR lookup. Dropping `"Touched areas"` only in `RenderPRBody` keeps `docs for` working without walking git history.
- **Parsing `~/.ssh/config` in Go instead of calling `ssh -G`:** OpenSSH config supports `Include`, `Match`, and wildcard host rules that are error-prone to reimplement. Calling `ssh -G` matches `git` behavior and stays fast in tests behind an injectable host resolver.

## Implementation notes

- **Test fixture and prompt updates:** Adding `## Overview` required updating minimal `closeout.md` test fixtures across `internal/change`, `internal/orchestrate`, and `internal/cli`, plus `internal/orchestrate/prompts/closeout.md`. Omitting relative `Docs:` links under `requireAbsolute` also required updating local bare-remote tests in `internal/cli`.
- **External CLI fallbacks:** `ssh -G` and `gh repo view` fail gracefully when absent or unauthenticated, so `good-vibes pr-body` still works offline with relative paths while `good-vibes pr` omits `Docs:` rather than emitting 404 links.
- **Renamed-then-deleted files:** `LastCommitWithPath` now uses `--diff-filter=d` instead of `--diff-filter=AM`, which resolves commits for renamed change files before `done` deletes them.

## Follow-ups

- Support GitHub Enterprise hostnames in `GitHubBaseURL` by matching configured enterprise hosts instead of hardcoding `github.com`.
