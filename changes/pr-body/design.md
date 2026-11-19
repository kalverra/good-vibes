# Design: Draft a concise PR body from a change's ADR

## Context

Three packages participate, respecting the existing downward dependency rule (`cli` -> `change` and `gitx`, `change` ->
`markdown` and `frontmatter`, never `change` -> `gitx`):

- **`internal/change`** owns `proposal.md`, `closeout.md`, `summary.md`, and ADR rendering (`done.go`). A closed ADR in
  `docs/decisions/<slug>.md` carries YAML front matter (`id`, `title`, `type`, `summary`, `touched`, `related`) and
  level-two sections `Context`, `Goals and non-goals`, `Decision` (prose plus Mermaid diagrams), `Consequences`,
  optional `Follow-ups`, and optional `Docs checked`.
- **`internal/gitx`** wraps `git` commands (`BlobAt`, `Head`, `runOptional`, `trimmed`) without touching `change`.
- **`internal/cli`** wires Cobra subcommands (`cli.go`), loads config (including `cfg.DecisionsDir`), and prints to
  `app.Stdout`.

```mermaid
flowchart TD
  CLI[cli: good-vibes pr-body] --> CFG[config: DecisionsDir, ChangesDir]
  CLI --> GITX[gitx: GitHubBaseURL,<br/>LastCommitWithPath]
  CLI --> CHG[change: RenderPRBody]
  CHG --> MD[markdown + frontmatter]
```

## Approach

### 1. Pure PR body renderer (`internal/change/prbody.go`)

Keep PR body formatting pure so both `good-vibes pr-body` and future `publish-prs` share one deterministic builder with
no git or filesystem side effects:

```go
type PRBodyLinks struct {
	Proposal string // permalink URL or repo-relative path; empty omits link
	Design   string
	ADR      string
}

type PRBodyInput struct {
	Slug     string
	ADRBody  string // preferred: full ADR file contents (front matter + body)
	Proposal string // fallback when ADRBody is empty
	Closeout string // optional fallback when ADRBody is empty
	Summary  string // optional fallback when ADRBody is empty
	Links    PRBodyLinks
}

func RenderPRBody(in PRBodyInput) (string, error)
```

Data flow inside `RenderPRBody`:

```mermaid
flowchart LR
  IN[ADR or active change] --> SPLIT[Split front matter<br/>and H2 sections]
  SPLIT --> INTENT["## Intent<br/>(Context + Decision prose,<br/>2-3 sentences)"]
  SPLIT --> MERMAID["## Changes: Mermaid<br/>(0-2 diagrams from Decision)"]
  SPLIT --> DETAILS["## Changes: details<br/>(Consequences / touched / phases)"]
  SPLIT --> NOTES["## Notes<br/>(0-3 trade-off bullets,<br/>omitted if empty)"]
  LINKS[PRBodyLinks] --> FOOTER["Footer<br/>Proposal · Design · ADR"]
  INTENT & MERMAID & DETAILS & NOTES & FOOTER --> OUT[Markdown stdout]
```

Section extraction rules:

- **Source selection:** Use `ADRBody` when non-empty (stripping YAML front matter and reading `touched:` if present).
  Otherwise assemble sections from `Proposal` (`Context`, `Decision`), `Closeout` (`Consequences`), and `Summary`
  (`Phases`). Return an error if both `ADRBody` and `Proposal` are empty.
- **`## Intent`:** Take the opening prose paragraph from `Context` (skipping fenced code blocks and lists) and the
  opening prose paragraph from `Decision` (skipping fenced code blocks and proposal-only meta paragraphs starting with
  `Why this way`, `Why \``, `Effort is`, `This beats`, or `No high-level doc`). Trim to 2–3 concise sentences total.
- **`## Changes`:**
  1. **Mermaid diagrams (0–2):** Scan `Decision` for ` ```mermaid ` fences and carry over the first two. Preserve a
     short 1-line caption immediately before a fence (such as `Before:` / `After:`), normalized to one line above the
     fence.
  2. **Collapsed `<details>` blocks:** Parse bullets from `Consequences` (e.g., `**What got easier:**` and remaining
     bullets other than `**What got harder:**`). For each item, emit a GitHub-safe collapsed block (blank line after
     `<summary>` and before `</details>`, HTML `<code>` instead of backticks inside `<summary>`):

     ```markdown
     <details>
     <summary>One-line summary</summary>

     - Short detail line

     </details>
     ```

     When `touched:` paths exist in the ADR front matter (and were not already listed), add one collapsed
     `<details><summary>Touched areas</summary>...</details>` block listing the touched paths. When rendering an active
     change without `Consequences`, summarize completed phases from `Summary` in `<details>` blocks instead.
- **`## Notes`:** Extract up to 3 trade-off/risk bullets from `Consequences` (specifically `**What got harder:**` and
  risk bullets). Omit the `## Notes` heading entirely when there are no notes.
- **Footer:** If at least one field in `PRBodyLinks` is non-empty, append:

  ```markdown
  ---

  Docs: [Proposal](<url>) · [Design](<url>) · [ADR](<url>)
  ```

  joining only the non-empty links with ` · `.

### 2. Deterministic GitHub permalinks (`internal/gitx/permalink.go`)

Because `good-vibes done` deletes `changes/<slug>/`, links to `proposal.md` and `design.md` at `HEAD` would 404 after
close-out. Resolving the last commit SHA where each path existed produces permanent GitHub blob URLs:

```mermaid
flowchart TD
  P[repo-relative path] --> AT{BlobAt HEAD?}
  AT -->|yes| HEAD_SHA[HEAD full SHA]
  AT -->|no, deleted by done| LOG["git log -n 1 --diff-filter=AM<br/>--format=%H HEAD -- path"]
  LOG -->|found| HIST_SHA[last-present SHA]
  LOG -->|never committed| NONE[omit link]
  HEAD_SHA & HIST_SHA --> GH{GitHub remote URL?}
  GH -->|yes| URL["https://github.com/owner/repo/blob/<sha>/<path>"]
  GH -->|no & exists on disk| REL[repo-relative path]
  GH -->|no & deleted| NONE
```

Two focused methods on `*gitx.Repo`:

- `GitHubBaseURL(remote string) (string, bool)`: runs `git remote get-url <remote>` (default `"origin"`) and parses
  `git@github.com:owner/repo(.git)`, `ssh://git@github.com/owner/repo(.git)`, and `https://github.com/owner/repo(.git)`
  into `https://github.com/owner/repo`. Returns `"", false` for non-GitHub hosts or missing remotes.
- `LastCommitWithPath(rev, relPath string) (string, bool, error)`: checks `BlobAt(rev, relPath)` first (returning
  `git rev-parse <rev>` if present), otherwise runs `git log -n 1 --diff-filter=AM --format=%H <rev> -- <relPath>`.
  Returns `"", false, nil` when the path never existed in git history.

### 3. Thin CLI command (`internal/cli/prbody.go`)

Add `good-vibes pr-body <slug> [--remote origin]` registered in `internal/cli/cli.go`:

1. Load config and validate `<slug>` via `change.ValidateSlug`.
2. Resolve the ADR path via `cfg.DecisionsDir(dir)` (`<decisionsDir>/<slug>.md`). If that file exists, read it as
   `ADRBody`; otherwise load the active change's `proposal.md` plus optional `closeout.md` and `summary.md`. If neither
   exists, return an error naming `<slug>`.
3. Best-effort permalink resolution via `gitx.New(dir)`: resolve `GitHubBaseURL(remote)` and `LastCommitWithPath` for
   `changes/<slug>/proposal.md`, `changes/<slug>/design.md`, and `<decisionsRel>/<slug>.md`. Any git error or missing
   remote degrades gracefully (falling back to repo-relative paths for files on disk, or omitting deleted files without
   a GitHub remote) so `pr-body` never fails offline.
4. Call `change.RenderPRBody` and print to `c.app.Stdout`.

### Trade-offs and rejected options

- **GitHub-only permalink parsing vs. multi-forge URL builders:** Supporting GitHub SSH/HTTPS remotes covers the primary
  workflow cleanly in ~20 lines of pure Go without guessing GitLab/Bitbucket blob URL schemes; non-GitHub remotes fall
  back to relative links cleanly.
- **Separate `pr-body` command vs. flag on `done`:** A standalone command works on any already-closed ADR as well as an
  active change, pipes cleanly into `gh pr create --body-file -`, and keeps `done` focused on closing.

## Verification

- Standard suite: `go test ./...`, `good-vibes docs lint`, and `good-vibes check pr-body`.
- **Renderer table tests (`internal/change/prbody_test.go`):**
  - Closed ADR with `Context`, `Decision` (Before/After Mermaid charts + meta paragraphs), `Consequences` (What got
    easier / What got harder), and `touched:` produces compact `## Intent`, `## Changes` (<=2 Mermaid charts +
    GitHub-safe `<details>` with blank lines and `<code>` in `<summary>`), `## Notes`, and the `Docs:` footer.
  - ADR with >2 Mermaid charts caps at 2; ADR with 0 Mermaid charts omits chart fences cleanly.
  - ADR with no trade-offs omits `## Notes`.
  - Active change fallback (no ADR yet) renders from `proposal.md` + `closeout.md`/`summary.md`.
  - Empty `PRBodyLinks` omits the footer; partial links join only non-empty entries.
- **Permalink & CLI tests (`internal/gitx/permalink_test.go`, `internal/cli/prbody_test.go`):**
  - `GitHubBaseURL` parses SSH (`git@github.com:...`), `ssh://`, HTTPS with/without `.git`, and rejects non-GitHub URLs.
  - `LastCommitWithPath` returns HEAD SHA for an existing ADR and the pre-deletion commit SHA for `proposal.md` /
    `design.md` after a `good-vibes done`-style deletion commit.
  - `good-vibes pr-body <slug>` works for a closed change (with GitHub permalinks to Proposal, Design, and ADR), an
    active change, an offline repo without remotes, and returns a clear error for an unknown slug.

## Risks

- **Free-form prose in older ADRs:** Older ADRs may lack `Consequences` or use different bullet wording. `RenderPRBody`
  treats every section beyond `Context`/`Decision` as optional and omits empty blocks rather than failing.
- **Shallow git clones:** In a shallow clone where the deletion commit's parent is outside history, `LastCommitWithPath`
  returns `ok = false` and omits the Proposal/Design links cleanly while keeping the ADR link.
- **Markdown backticks inside `<summary>`:** GitHub does not render markdown inside `<summary>`; the formatter converts
  inline `` `code` `` spans in `<summary>` to `<code>code</code>` so summaries render cleanly.

## TODO

Effort: easy (pure Markdown-to-Markdown renderer over existing ADR/change sections, two small gitx helpers, a thin CLI
command, and generated command docs with no state machine or concurrency invariants)

### Phase 1: Pure ADR-to-PR-body renderer

- [x] Add `PRBodyInput`, `PRBodyLinks`, and `RenderPRBody` in `internal/change/prbody.go` to draft `## Intent`,
      `## Changes` (up to 2 captioned Mermaid diagrams plus GitHub-safe `<details>` blocks with `<code>` in
      `<summary>`), optional `## Notes`, and the `Docs: [Proposal] · [Design] · [ADR]` footer from an ADR or active
      change fallback, with table tests in `internal/change/prbody_test.go`.

### Phase 2: GitHub permalinks, `good-vibes pr-body` CLI command, and living docs

- [x] Add `GitHubBaseURL` and `LastCommitWithPath` in `internal/gitx/permalink.go` and wire
      `good-vibes pr-body <slug> [--remote origin]` in `internal/cli/prbody.go` and `internal/cli/cli.go` (resolving ADR
      first, falling back to active change files, and resolving Proposal/Design/ADR permalinks with offline fallback),
      with tests in `internal/gitx/permalink_test.go` and `internal/cli/prbody_test.go`.
- [x] Docs: regenerate `docs/reference/commands.md` via `good-vibes docs generate` and document `good-vibes pr-body` in
  `docs/concepts/change-lifecycle.md`.

## Reviews

- [x] Final review: agy@gemini-4-hydrogen-high
