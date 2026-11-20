# Design: Make PR bodies visual, concise, and link cleanly on GitHub

## Context

Four packages cooperate to turn a finished change into a GitHub pull request description:

```mermaid
flowchart LR
  ORCH[internal/orchestrate/closeout.go] -->|writes & validates| CHG[internal/change]
  TPL[internal/templates/files/skills/close] -.->|embeds CloseoutGuide| CHG
  CHG -->|done.go -> RenderDecision| DOCS[internal/docs]
  CHG -->|prbody.go -> RenderPRBody| CLI[internal/cli]
  GITX[internal/gitx/permalink.go] -->|GitHubBaseURL & LastCommitWithPath| CLI
  CLI -->|publish.go -> RenderPR| PUB[internal/publish]
```

Current constraints and invariants:

- `internal/change/closeout.go` embeds `closeout_guide.md` as `CloseoutGuide`; `TestCloseSkillHoldsCloseoutGuide` enforces that `internal/templates/files/skills/close/SKILL.md` contains `CloseoutGuide` verbatim.
- `internal/change/done.go` copies `ProposalSections` (`Context`, `Goals and non-goals`, `Decision`) and appends `CloseoutSections` (`Consequences`, `Alternatives considered`, `Implementation notes`, `Follow-ups`) plus optional `Docs checked` into `docs/decisions/<slug>.md`, stamping `touched` and `related` in YAML front matter.
- `internal/docs/lookup.go` uses ADR `touched` front matter for offline `good-vibes docs for <path>` queries. Keeping `touched` in ADR front matter preserves that contract.
- `internal/change/prbody.go` reads `Context`, `Decision`, `Consequences`, and `touched` from the ADR (or active change files), extracts Mermaid fences only from `Decision`, wraps every non-note Consequences bullet in `<details>`, appends a `"Touched areas"` `<details>` block, and formats `Docs:` links supplied by `internal/cli/prbody.go`.
- `internal/gitx/permalink.go` only parses literal `github.com` remote URLs (`git@github.com:` or `https://github.com/...`). Any SSH host alias causes `GitHubBaseURL` to return `false`, and `resolvePRBodyLinksAt` falls back to bare repo-relative paths while dropping deleted files (`proposal.md`, `design.md`).

## Approach

### 1. Required post-implementation Mermaid diagram in close-out

Add `"Overview"` as the first entry in `change.CloseoutSections`:

```go
var CloseoutSections = []string{
	"Overview",
	"Consequences",
	"Alternatives considered",
	"Implementation notes",
	"Follow-ups",
}
```

In `Closeout.Sections()` (`internal/change/closeout.go`), validate that the `Overview` section is non-empty and contains at least one `mermaid` code fence (`markdown.HasFence(body, "mermaid")`). When missing, report:

`"## Overview" must include a mermaid diagram visualizing the overall changes`

Because `runner.writeCloseout` (`internal/orchestrate/closeout.go`) calls `closeout.Sections()` and feeds any error to `closeoutRepairPrompt`, an orchestrated close-out turn that omits the diagram automatically gets one repair turn with that exact message.

Update `internal/change/closeout_guide.md` (and keep `internal/templates/files/skills/close/SKILL.md` and `.agents/skills/gv-close/SKILL.md` in sync) to instruct the author/agent to:

- Start `closeout.md` with `## Overview` containing a high-level Mermaid diagram (such as a Before/After or component/flow chart) showing what actually shipped, informed by `proposal.md`'s `## Decision` diagram when one exists.
- Keep `## Consequences` bullets concise with clear category leads (`Easier:`, `Harder:`, `Revisit:`).

`done.go` requires no structural rewrite beyond iterating `CloseoutSections`: `## Overview` is appended right after `## Decision` and before `## Consequences` in the rendered ADR. Existing ADRs without `## Overview` remain valid.

```mermaid
flowchart LR
  PROP[proposal.md Decision diagram] -.->|informs| CLOSE[closeout.md ## Overview]
  CLOSE -->|validated: HasFence mermaid| DONE[good-vibes done]
  DONE --> ADR[docs/decisions/slug.md]
  ADR -->|prefer ## Overview, fallback ## Decision| PRBODY[RenderPRBody]
```

### 2. Clean, non-redundant `## Changes` and `## Notes` in `prbody.go`

In `internal/change/prbody.go`:

- **Diagram source:** Add `overview string` to `prSource`, read from `## Overview` in `ADRBody` (or `Closeout` in the active-change fallback). Extract up to `maxPRMermaidDiagrams` (2) Mermaid fences from `src.overview`; only if none are found, fall back to `src.decision`.
- **Drop `"Touched areas"`:** Remove `touched` front-matter parsing and `"Touched areas"` block generation from `RenderPRBody`. ADR front matter `touched` is unchanged.
- **Plain-text category headers:** Extend `parseStandaloneCategory` to accept both bolded (`**Harder:**`) and unbolded standalone lines ending in `:` (`Harder:`, `Revisit:`, `Easier:`, `What got harder:`, `What we would revisit:`, `Risks:`). Both forms update `currentCategory` instead of appending to the previous bullet.
- **Zero-duplication detail rendering:** Change `splitBulletSummary` to return `(summary, detail string, collapsible bool)`:
  - Strip generic inline category prefixes (`**What got easier:**`, `**Easier:**`, `Easier:`) before splitting.
  - If the bullet starts with a specific `**Bold lead:** rest`, return `(lead, rest, true)` — the lead is the `<summary>` and only `rest` goes inside `<details>`.
  - Otherwise, if the bullet has at least two sentences and the first sentence fits within `maxSummaryLen` (80 chars), return `(trimTrailingPeriod(sents[0]), join(sents[1:]), true)` — the opening sentence is the `<summary>` and only the remaining sentences go inside `<details>`.
  - Otherwise (single sentence or long opening sentence), return `("", bullet, false)` and render it as a plain Markdown bullet (`- <bullet>`) in `## Changes` after any diagrams, with no `<details>` wrapper and no `...` truncation.

```mermaid
flowchart TD
  B[Non-note Consequences bullet] --> P{Explicit bold lead<br/>not Easier?}
  P -->|yes| D1["details: summary=lead, body=rest"]
  P -->|no| S{"2+ sentences &<br/>first <= 80 chars?"}
  S -->|yes| D2["details: summary=sent 1, body=sent 2..N"]
  S -->|no| PLAIN["plain bullet: - text"]
```

### 3. Reliable GitHub permalinks across SSH aliases and publish

Two seams fix broken `Docs:` links:

```mermaid
sequenceDiagram
  participant CLI as cli (pr-body / publish)
  participant GITX as gitx.Repo
  participant SSH as ssh -G <host>
  participant GH as gh repo view
  CLI->>GITX: GitHubBaseURL(remote)
  GITX->>GITX: git remote get-url <remote>
  alt literal github.com URL
    GITX-->>CLI: https://github.com/owner/repo
  else SCP or ssh:// with host alias
    GITX->>SSH: resolve hostname (local config only)
    SSH-->>GITX: hostname github.com
    GITX-->>CLI: https://github.com/owner/repo
  else unmatched
    GITX-->>CLI: "", false
    CLI->>GH: gh repo view --json url (fallback)
    GH-->>CLI: https://github.com/owner/repo
  end
```

- **SSH host alias resolution (`internal/gitx/permalink.go`):**
  - Keep `parseGitHubRemoteURL` as the fast path for literal `github.com` URLs.
  - When a remote is SCP-style (`git@<alias>:<owner>/<repo>.git`) or `ssh://.../<owner>/<repo>` with a non-`github.com` host, extract `(host, owner, repo)` and run `ssh -G <host>` (a local-only `~/.ssh/config` lookup, injectable for tests) to inspect the `hostname` line. If it equals `github.com`, return `https://github.com/<owner>/<repo>`.
  - In `LastCommitWithPath`, switch `--diff-filter=AM` to `--diff-filter=d` so renamed or copied change files also resolve to a valid commit SHA.
- **CLI fallback and link policy (`internal/cli/prbody.go`, `internal/cli/publish.go`):**
  - Introduce a `prLinkOptions{requireAbsolute bool}` (or separate boolean parameter) on `resolvePRBodyLinksAt`.
  - When `repo.GitHubBaseURL(remote)` returns `false`, fall back to `gh repo view --json url -q .url` (local repo dir, short timeout, injectable in tests) to obtain the canonical `https://...` repo URL.
  - `good-vibes pr` (`renderPRForRevision` in `internal/cli/publish.go`) sets `requireAbsolute: true` so it never emits bare relative paths into a GitHub PR body; if no absolute base URL can be resolved, the `Docs:` footer is omitted rather than emitting 404 links.
  - `good-vibes pr-body <slug>` keeps `requireAbsolute: false` so offline local runs outside GitHub still fall back to repo-relative paths for files on disk.

### Trade-offs and rejected options

- **Enforcing Mermaid diagrams in `proposal.md` instead of `closeout.md`:** Rejected because proposal diagrams describe pre-implementation intent and can drift from what shipped; close-out has the proposal, design, and handoffs in context and runs right before the ADR and PR body are created.
- **Removing `touched` from ADR front matter:** Rejected because `good-vibes docs for <path>` depends on it for fast offline ADR lookup without scanning git history.
- **Parsing `~/.ssh/config` in Go instead of `ssh -G`:** Rejected because `ssh -G` handles `Include` directives, `Match` blocks, and wildcard host patterns identically to `git`/`ssh` without reimplementing OpenSSH config parsing.

## Verification

- Standard suite: `go test ./... && golangci-lint run && good-vibes check`.
- **Close-out validation:** `Closeout.Sections()` rejects a missing `## Overview`, an empty `## Overview`, or an `## Overview` without a `mermaid` fence, and accepts one with a `mermaid` fence. Orchestrated close-out triggers one repair turn when `## Overview` lacks a Mermaid diagram and succeeds once repaired.
- **ADR assembly:** `good-vibes done` writes `## Overview` between `## Decision` and `## Consequences` and preserves `touched` front matter.
- **PR body rendering:**
  - Closed ADR with `## Overview` Mermaid diagram and `## Decision` diagram renders the `## Overview` diagram first in `## Changes`.
  - Older ADR without `## Overview` falls back to `## Decision` diagrams.
  - `"Touched areas"` never appears in `RenderPRBody` output even when `touched` is set in ADR front matter.
  - Plain-text `Harder:` and `Revisit:` standalone lines (as in `pr-triage` #68) route their bullets into `## Notes` and do not glue onto the previous bullet.
  - Multi-sentence un-leaded bullets (as in `pr-triage` #69) place sentence 1 in `<summary>` and sentences 2+ in `<details>` with zero duplication; single-sentence or >80-char opening bullets render as plain `- ` bullets with no `<details>` wrapper.
- **GitHub permalinks:**
  - `GitHubBaseURL` resolves `git@github.com-work:org/repo.git` when `ssh -G github.com-work` reports `hostname github.com`, and returns `false` when it resolves elsewhere or `ssh` fails.
  - `LastCommitWithPath` returns the last pre-deletion commit SHA for `changes/<slug>/proposal.md` and `changes/<slug>/design.md` after `done` deletes the folder, and the branch head SHA for `docs/decisions/<slug>.md`.
  - `resolvePRBodyLinksAt` falls back to `gh repo view --json url` when `GitHubBaseURL` returns `false`, and omits relative links when `requireAbsolute` is true.

## Risks

- **Tighter close-out gate:** Existing manual workflows or custom `implement.prompts.closeout` overrides that do not mention `## Overview` will fail close-out validation until updated. Mitigation: the validation error explicitly names `## Overview` and the required `mermaid` fence, and orchestrated runs get an automatic repair turn with that message.
- **Existing tests with fixture closeouts:** Tests across `internal/change`, `internal/orchestrate`, and `internal/cli` that build minimal `closeout.md` fixtures will fail until they include `## Overview` with a Mermaid fence. Mitigation: update fixtures in Phase 1 so the full suite stays green at every phase boundary.
- **Missing `ssh` or `gh` binaries in minimal environments:** Both lookups are fallbacks; if `ssh` or `gh` is absent or exits non-zero, they fail gracefully without breaking `pr-body` for standard `github.com` remotes or offline local runs.

## TODO

### Phase 1: Require post-implementation Mermaid overview in close-out and ADR

Complexity: medium (coordinates close-out validation, embedded guide/skill templates, ADR rendering, and close-out test fixtures across three packages)
Risk: medium (tightens the close-out contract that gates `good-vibes done` and orchestrated close-out turns, though covered by unit and template-sync tests)

- [x] Add `Overview` as the first required section in `change.CloseoutSections` (`internal/change/closeout.go`), require a `mermaid` fence in `Closeout.Sections()`, carry it into ADRs in `internal/change/done.go`, and update affected close-out and orchestrate tests
- [x] Update `internal/change/closeout_guide.md`, `internal/templates/files/skills/close/SKILL.md`, and `.agents/skills/gv-close/SKILL.md` to require the `## Overview` Mermaid diagram (informed by `proposal.md`) and clean `Consequences` category leads, keeping `TestCloseSkillHoldsCloseoutGuide` green
- [x] Docs: update `docs/concepts/change-lifecycle.md` to document `## Overview` in close-out and rendered ADRs

### Phase 2: Clean PR body rendering and diagram priority

Complexity: low (self-contained Markdown parsing and rendering in `internal/change/prbody.go` with table-driven unit tests)
Risk: low (pure deterministic formatting with no external I/O or persistent state changes)

- [x] Update `RenderPRBody` in `internal/change/prbody.go` to prefer Mermaid diagrams from `## Overview` (falling back to `## Decision` for older ADRs) and remove `"Touched areas"` from PR body output while leaving ADR `touched` front matter intact, with unit tests
- [x] Fix `parseConsequences` and `splitBulletSummary` in `internal/change/prbody.go` to parse plain-text standalone category headers (`Harder:`, `Revisit:`, `Easier:`, `Risks:`) and eliminate `<summary>`/`<details>` duplication (stripping the summary sentence from collapsible bodies and rendering un-splittable items as plain bullets), with unit tests covering the `pr-triage` #68 and #69 shapes

### Phase 3: Reliable GitHub permalinks across SSH aliases and publish

Complexity: medium (spans `internal/gitx` remote/SSH alias resolution, `internal/cli` `gh` fallback, and publish vs. local link policy)
Risk: medium (depends on local `ssh -G` and `gh` CLI behavior verified through injected runners, and affects every published PR footer)

- [x] Extend `Repo.GitHubBaseURL` in `internal/gitx/permalink.go` to resolve SSH host aliases via local `ssh -G <host>` and update `LastCommitWithPath` to use `--diff-filter=d`, with unit tests for alias resolution and deleted-file history
- [x] Update `resolvePRBodyLinksAt` in `internal/cli/prbody.go` and `renderPRForRevision` in `internal/cli/publish.go` to fall back to `gh repo view --json url` when git remote parsing fails and omit bare relative links when publishing to GitHub, with unit tests
- [x] Docs: update `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` for diagram-first PR bodies, removal of `"Touched areas"`, and SSH-alias / GitHub permalink resolution

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
