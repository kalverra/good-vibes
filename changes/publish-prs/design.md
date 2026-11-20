# Design: Push finished changes and open pull requests, stacked when dependent

## Context

After `auto-close` and `sign-commits-on-land`, an approved orchestrated run leaves a closed ADR and signed commits on
`run.Branch`, and `good-vibes pr-body <slug>` (`internal/cli/prbody.go`) deterministically renders the Markdown PR body
via `change.RenderPRBody` (`internal/change/prbody.go`) with GitHub permalinks via `gitx.Repo.LastCommitWithPath`
(`internal/gitx/permalink.go`).

Three gaps remain before a branch can become a pull request without manual commands:

1. **No base branch on `Run`.** `internal/orchestrate/run.go:454-462` stores `run.Base` (the starting commit SHA) but
   does not record the starting branch name. When a person checks out branch `a` and runs `implement b`, `run.json`
   cannot distinguish "branched from `main`" from "branched from `a`".
2. **PR body loader assumes working-tree `HEAD`.** `loadPRBodySource` and `resolvePRBodyLinks` in
   `internal/cli/prbody.go:66-152` read files from the main checkout disk and resolve permalinks against `HEAD`. When
   publishing `run.Branch` from the landing screen while the main checkout is still on `main`, the ADR and pre-close
   commits exist only on `run.Branch`, not on `main`.
3. **No push or provider layer.** `internal/gitx` has no remote fetch/push/default-branch helpers,
   `internal/tui/land.go` offers only `m` (merge), `c` (switch), `s` (sign), `p` (grouping), and `b` (keep), and
   `implement.final.land` allows only `ask`, `merge`, `checkout`, and `none`.

```mermaid
flowchart LR
  subgraph today[Current post-run flow]
    ORCH[orchestrate: run.Branch + auto-close] --> LAND[tui/land: p group, s sign, m/c/b]
    LAND -.exit.-> PRB[cli/prbody: reads disk + HEAD]
    PRB -.by hand.-> PUSH[git push]
    PUSH -.by hand.-> GH[gh pr create / gh stack]
  end
```

### Constraints and invariants

- **Auth stays outside good-vibes.** Credentials live in `git` and `gh`. Never store tokens or call the GitHub
  REST/GraphQL API directly.
- **Non-interactive `gh stack` safety.** Per `gh stack` behavior, `gh stack link <base> <pr-url>...` creates or updates
  a GitHub stack from PR URLs without relying on local `gh stack` tracking state and without pushing branches behind our
  back. Exit code `9` means GitHub Stacks is not enabled on the repository.
- **No silent destructive force-pushes.** Re-running publish after re-grouping or signing locally may diverge from an
  earlier push. Only allow `--force-with-lease` when the remote branch tip equals `run.PublishedHead` (the exact SHA
  good-vibes last pushed); refuse whenever another person or tool pushed to the remote branch.
- **Interactive TTY handoff.** On the landing screen, `git push` (SSH passphrase / credential helper) and `gh` may need
  terminal I/O. Reuse Bubble Tea's `tea.Exec` pattern established by `signCommand` in `internal/tui/land.go:149-170`.
- **Unattended publishing is opt-in and soft-failing.** `implement.final.land` stays `"ask"` by default. When set to
  `"pr"`, a publish failure warns and leaves the branch intact without failing the run.

## Approach

### Architecture and new package seam

Add `internal/publish` as a provider-agnostic publishing package beneath `internal/cli`, depending only on
`internal/gitx`, `internal/change`, and `internal/config`:

```mermaid
flowchart TD
  CLI[internal/cli: pr command + land.go] --> PUB[internal/publish: plan, push, open/update, stack]
  CLI --> TUI[internal/tui: land screen Open PR]
  TUI -->|callback via tea.Exec| CLI
  PUB --> GITX[internal/gitx: push, remote ref, default branch, ShowAt, permalinks]
  PUB --> CH[internal/change: RenderPRBody + PRTitle]
  PUB --> PROV[publish.Provider interface]
  PROV --> GH[publish.GitHubProvider: gh + gh stack link]
```

### Configuration and run state

Add `[publish]` to `internal/config/config.go` and `internal/config/defaults.toml`, plus `LandPR = "pr"` to
`implement.final.land`:

```go
type PublishConfig struct {
    // Provider is "github" (default) or "".
    Provider string `toml:"provider"`
    // Remote is the git remote to push branches to (default "origin").
    Remote string `toml:"remote"`
    // Draft opens new pull requests as drafts by default (default true).
    Draft bool `toml:"draft"`
    // Base is the default trunk branch; empty auto-detects the remote default branch.
    Base string `toml:"base"`
}
```

Extend `orchestrate.Run` (`internal/orchestrate/state.go`):

```go
type Run struct {
    // ...
    // BaseBranch is the checked-out branch name when the run started (empty if detached HEAD).
    BaseBranch string `json:"base_branch,omitempty"`
    // PublishedHead is the last local commit SHA good-vibes pushed for this run.
    PublishedHead string `json:"published_head,omitempty"`
    // PR records the pull request opened or updated for this run.
    PR *PRState `json:"pr,omitempty"`
}

type PRState struct {
    Number int    `json:"number"`
    URL    string `json:"url"`
    Base   string `json:"base"`
    Draft  bool   `json:"draft,omitempty"`
}
```

At run start (`internal/orchestrate/run.go`), record `r.run.BaseBranch` from `repo.CurrentBranch()` (ignoring detached
HEAD). When `stacked-runs` lands later, it sets `r.run.BaseBranch` to the dependency's branch name and plugs straight
into the same publish logic.

### Safe push and remote helpers (`internal/gitx/remote.go`)

Add focused helpers to `internal/gitx`:

- `RemoteBranchSHA(remote, branch string) (sha string, ok bool, err error)` via
  `git ls-remote --heads <remote> <branch>`.
- `DefaultBranch(remote string) (string, error)` via `git symbolic-ref --short refs/remotes/<remote>/HEAD`, falling back
  to `gh` or `main` if unset.
- `PushBranch(remote, branch, leaseSHA string) error`:
  - Empty `leaseSHA`: `git push -u <remote> refs/heads/<branch>:refs/heads/<branch>`.
  - Non-empty `leaseSHA`:
    `git push --force-with-lease=refs/heads/<branch>:<leaseSHA> -u <remote> refs/heads/<branch>:refs/heads/<branch>`.

Push decision table inside `internal/publish`:

```mermaid
stateDiagram-v2
  [*] --> Inspect: query remoteSHA + localSHA
  Inspect --> UpToDate: remoteSHA == localSHA
  Inspect --> FastForward: remoteSHA == "" or IsAncestor(remoteSHA, localSHA)
  Inspect --> Diverged: remoteSHA != localSHA and not ancestor
  Diverged --> LeasePush: remoteSHA == run.PublishedHead
  Diverged --> Refuse: remoteSHA != run.PublishedHead (foreign commits)
  FastForward --> Pushed: PushBranch(remote, branch, "")
  LeasePush --> Pushed: PushBranch(remote, branch, remoteSHA)
  UpToDate --> Pushed: skip push
```

### Provider seam and GitHub adapter (`internal/publish/`)

```go
type PR struct {
    Number int
    URL    string
    Head   string
    Base   string
    Draft  bool
    State  string // "OPEN", "MERGED", "CLOSED"
}

type PRRequest struct {
    Head  string
    Base  string
    Title string
    Body  string
    Draft bool
}

type Provider interface {
    Name() string
    EnsureReady(ctx context.Context, dir string) error
    FindPR(ctx context.Context, dir, head string) (*PR, error)
    CreatePR(ctx context.Context, dir string, req PRRequest) (*PR, error)
    UpdatePR(ctx context.Context, dir string, number int, req PRRequest) (*PR, error)
    LinkStack(ctx context.Context, dir, base string, prs []PR) error
}
```

`GitHubProvider` (`internal/publish/github.go`) runs `gh` via an injectable `ExecFunc` (no shell):

- `EnsureReady`: verifies `gh` is on `PATH` and `gh auth status` succeeds.
- `FindPR`: `gh pr list --head <head> --state open --json number,url,headRefName,baseRefName,isDraft,state --limit 1`.
- `CreatePR`: `gh pr create --head <head> --base <base> --title <title> --body-file -` plus `--draft` when `req.Draft`
  is true (reading `req.Body` from stdin), then queries `gh pr view <url> --json ...` for the structured `PR`.
- `UpdatePR`: `gh pr edit <number> --base <base> --title <title> --body-file -`, keeping the PR's existing draft/ready
  state intact so re-publishing never silently flips a ready PR back to draft.
- `LinkStack`: runs `gh stack link --base <base> <pr1.URL> <pr2.URL> ...` using PR URLs (never bare branch names, so
  `gh stack` never mutates local stack tracking or pushes branches). If `gh stack` is not installed or exits with code
  `9` (GitHub Stacks unavailable on repo), returns `ErrStacksUnsupported`; the publisher logs a warning and keeps the
  chained-base PRs successful.

### Revision-aware PR title and body (`internal/change/prbody.go`, `internal/cli/prbody.go`)

- Add `change.PRTitle(in PRBodyInput, fallback string) string`: extracts the H1 title from `ADRBody`, else `Proposal`,
  else `fallback` (`run.Title` or `slug`).
- Extract `loadPRBodySourceAt(cfg, dir, rev, slug)` so:
  - When `rev == ""` (standalone `good-vibes pr-body <slug>`), it keeps reading from disk and resolving permalinks from
    `HEAD`.
  - When `rev != ""` (publishing `run.Branch`), it reads `docs/decisions/<slug>.md` (falling back to
    `changes/<slug>/proposal.md`, `closeout.md`, `summary.md`) via `repo.ShowAt(rev, path)` and resolves permalinks via
    `repo.LastCommitWithPath(rev, path)` **after** pushing `run.Branch`, so every GitHub permalink points to a pushed
    commit SHA even when the main checkout is on `main`.

### Base resolution, ordering, and stacking (`internal/publish/plan.go`)

```mermaid
sequenceDiagram
  participant Caller as CLI / Landing screen
  participant Plan as publish.Plan
  participant Git as gitx.Repo
  participant Prov as GitHubProvider

  Caller->>Plan: Plan(items, opts)
  Plan->>Git: resolve trunk + each item's base branch
  Plan->>Plan: topological sort (bottom to top), reject cycles
  loop each item in order
    Caller->>Git: safe push item.Branch
    Caller->>Caller: render PRTitle + RenderPRBody at item.Branch
    Caller->>Prov: FindPR -> CreatePR (draft default) or UpdatePR
    Caller->>Caller: save run.PublishedHead + run.PR, delete checkpoint refs
  end
  opt item base != trunk (stacked)
    Caller->>Prov: LinkStack(trunk, chain PR URLs)
    Note over Caller,Prov: ErrStacksUnsupported logs warning; PRs stay open with chained bases
  end
```

Base branch precedence for one change:

1. Explicit `--base <branch>` flag (single-change CLI only).
2. `run.BaseBranch` when non-empty and not equal to `run.Branch`.
3. A `depends_on` change whose local run branch tip is an ancestor of `run.Branch`.
4. `cfg.Publish.Base` when non-empty.
5. Remote default branch (`gitx.Repo.DefaultBranch`).

Preconditions for stacked PRs:

- If `base != trunk` and `base` is not included earlier in the current batch, `publish` checks
  `RemoteBranchSHA(remote, base)` and `FindPR(ctx, dir, base)`. If `base` is not pushed yet, it refuses cleanly
  (`base branch "<base>" is not pushed yet; publish it first or pass --base <trunk>`) rather than opening a PR against
  `main` with duplicate commits.
- When `base` has an open PR, `LinkStack` passes `[basePR, pr]` (or the full bottom-to-top batch chain) to
  `gh stack link --base <trunk> ...`.

### CLI command and landing screen (`internal/cli/publish.go`, `internal/cli/land.go`, `internal/tui/land.go`)

- **Command:** `good-vibes pr [slug...]` (with `--all`, `--draft`, `--ready`, `--base`, `--remote`, `--dry-run`).
  - `--draft` and `--ready` are mutually exclusive; omitting both uses `cfg.Publish.Draft` (default `true`).
  - `--all` selects every finished run whose local branch exists and is not yet merged into trunk, ordered bottom-first.
  - Replays checkpoints onto `run.Branch` first if the run worktree still exists (same rule as `commit`), then
    publishes.
  - After a successful push + PR create/update, removes `refs/good-vibes/<slug>/*` checkpoint refs while keeping the
    local branch intact for follow-up review fixes.
  - Injects `App.PublishProvider func(config.PublishConfig) (publish.Provider, error)` on `cli.App` for deterministic
    CLI tests.
- **Landing screen (`internal/tui/land.go`, `internal/cli/land.go`):**
  - Add `LandOpenPR LandAction = "open-pr"` and `OpenPR func() (LandPRResult, error)` + `PRLabel string` to
    `tui.LandOptions`.
  - Ready view adds option `o`: `Open draft PR against <base>` (or `Open PR against <base>` when `draft = false`, or
    `Update PR #<n>` when `run.PR != nil`). In the recovery view (`m.problem != nil`), `o` remains `LandOverwrite`
    (mirroring `s` for `LandSign` vs. `LandStash`).
  - Pressing `o` executes `opts.OpenPR` through `tea.Exec` (`publishCommand`, same pattern as `signCommand`) so
    `git push` or `gh` prompts own the TTY. Success exits the screen and prints the PR URL; failure returns to the ready
    view with the error in `m.note` so the person can retry or keep the branch.
- **Unattended mode (`implement.final.land = "pr"`):**
  - After `replayForLanding`, `applyLand` calls the single-change publish flow. Any push or provider error prints a
    warning naming `good-vibes pr <slug>` and returns `nil` so the finished run never fails.

### Rejected options

- **Using `gh stack submit --auto` with local stack tracking.** `gh stack submit` requires local stack tracking files
  (`gh stack init`/`add`), auto-generates generic titles/bodies (requiring a second `gh pr edit` pass), and owns branch
  pushes itself, bypassing our `PublishedHead` force-push guard. `gh pr create`/`edit` + `gh stack link` gives exact
  control over safe pushes, `pr-body`, `draft`, and stack linking without touching local stack state.
- **Direct GitHub REST/GraphQL client.** Forces good-vibes to own OAuth/PAT storage, enterprise host auth, and stack API
  changes. Driving `gh` keeps auth zero-config and matches the existing `tickets` philosophy.
- **Making `stacked-runs` a hard prerequisite.** Recording `run.BaseBranch` at run start decouples stacked PR publishing
  from automated dependent-run scheduling while giving `stacked-runs` the exact field it will populate later.

## Verification

- **Unit tests (`internal/gitx`, `internal/change`, `internal/publish`):**
  - `gitx` remote helpers against a local bare git repo: `RemoteBranchSHA`, `DefaultBranch`, fast-forward `PushBranch`,
    `--force-with-lease` push succeeding when remote matches `leaseSHA` and failing when remote moved.
  - `change.PRTitle` extracting ADR H1, proposal H1, and fallback.
  - `publish` push safety matrix: fresh branch, up-to-date branch (no push), fast-forward, diverged matching
    `PublishedHead` (safe lease push), diverged with foreign remote commits (refused with error).
  - `GitHubProvider` with fake `ExecFunc`: exact argv and stdin body for `FindPR`, `CreatePR` (with and without
    `--draft`), `UpdatePR` (never passes `--draft`), and `LinkStack` (PR URLs in bottom-to-top order, plus exit code `9`
    and missing `gh stack` mapping to `ErrStacksUnsupported`).
  - `publish.Plan`: base resolution precedence, cycle rejection, topological ordering of a 3-change stack `a <- b <- c`,
    and refusal when an unpushed parent base is missing from the batch.
- **TUI and CLI integration tests (`internal/tui`, `internal/cli`):**
  - `tui/land_test.go`: `o` triggers `LandOpenPR` in ready view (and stays `LandOverwrite` in recovery view); success
    exits with `LandOpenPR`; error keeps the screen open with `m.note` set; label reflects draft/ready/existing PR.
  - `cli`: `good-vibes pr <slug>` (draft default, `--ready`, `--base`, `--dry-run`, idempotent re-run updating existing
    PR, checkpoint ref cleanup, local branch preserved).
  - `cli`: `good-vibes pr a b c` and `--all` publishing a 3-branch stack in order and calling `LinkStack`, plus graceful
    warning when `LinkStack` returns `ErrStacksUnsupported`.
  - `cli`: landing screen `o` on an auto-closed run while main checkout stays on `main`: verifies `pr-body` reads the
    ADR from `run.Branch` (not `main`) and resolves GitHub permalinks against pushed commits on `run.Branch`.
  - `cli`: `implement.final.land = "pr"` succeeds cleanly and degrades to warning-only on provider/push failure without
    failing the run.
- Standard checks: `go test -race ./...`, `golangci-lint run ./...`, `good-vibes docs generate --check`,
  `good-vibes docs names`, `good-vibes docs fences`, `good-vibes check publish-prs`.

## Risks

- **Accidental force-push over collaborator commits.** Guarded by comparing remote tip against `run.PublishedHead` and
  using `--force-with-lease=<ref>:<sha>`; any foreign commit refuses instead of overwriting.
- **Broken permalinks if PR body renders before push or against `main`.** Always push `run.Branch` first, then load ADR
  and resolve `LastCommitWithPath(run.Branch, ...)` so every SHA in the PR footer exists on GitHub.
- **`gh stack` missing or disabled on a repository.** Handled via `ErrStacksUnsupported`: PRs are still opened with the
  exact chained `--base` branches so reviewers see narrow diffs, and a warning notes that GitHub Stacks linking was
  skipped.
- **TTY corruption during `git push` or `gh` inside Bubble Tea.** Routing `OpenPR` through `tea.Exec` releases
  alt-screen and raw mode before invoking git/gh, matching the tested `signCommand` path.
- **Partial batch failure midway through a stack.** Publishing bottom-to-top saves `run.PublishedHead` and `run.PR`
  after each change succeeds; a failure on change 2 leaves change 1 published and idempotently skipped/updated on rerun.

## TODO

### Phase 1: Base branch tracking, config, and git remote helpers

Complexity: low (adds config keys, run state fields, and self-contained git remote wrappers) Risk: low (well-scoped
helpers with bare-repo unit tests)

- [x] Add `[publish]` config (`provider`, `remote`, `draft = true`, `base`) and `implement.final.land = "pr"` to
      `internal/config/config.go` and `internal/config/defaults.toml`, with validation and config tests.
- [x] Record `BaseBranch` at run start (`internal/orchestrate/run.go`), add `BaseBranch`, `PublishedHead`, and
      `PR *PRState` to `orchestrate.Run` (`internal/orchestrate/state.go`), and add `RemoteBranchSHA`, `DefaultBranch`,
      and `PushBranch` (with `--force-with-lease`) to `internal/gitx/remote.go` with bare-repo unit tests.

### Phase 2: Provider seam, GitHub adapter, and stack publisher

Complexity: high (safe push state machine, stacked base ordering, and `gh`/`gh stack` adapter) Risk: high (coordinates
outward git push safety with lease checks and external CLI integration)

- [x] Add `change.PRTitle` (`internal/change/prbody.go`) and create `internal/publish` with the `Provider` interface,
      safe push state machine (`PublishedHead` lease check), base resolution and bottom-to-top stack planner, and
      `GitHubProvider` driving `gh` (`pr list`, `pr create`, `pr edit`) and `gh stack link` (gracefully handling
      `ErrStacksUnsupported`). Include unit tests for every push state, draft default vs. ready, idempotent updates,
      3-branch stack linking, and cycle/unpushed-base refusals.

### Phase 3: Standalone `pr` command and revision-aware PR body

Complexity: medium (revision-aware PR body rendering, checkpoint replay, and CLI command) Risk: medium (reads git
revisions across branches and cleans up checkpoint refs)

- [x] Make `loadPRBodySource` and `resolvePRBodyLinks` (`internal/cli/prbody.go`) revision-aware (reading from
      `repo.ShowAt(rev, ...)` and `LastCommitWithPath(rev, ...)` when publishing a branch while keeping `pr-body`
      unchanged for `HEAD`), add `App.PublishProvider`, and implement `good-vibes pr [slug...]` (`--all`, `--draft`,
      `--ready`, `--base`, `--remote`, `--dry-run`) in `internal/cli/publish.go` with checkpoint replay, checkpoint ref
      cleanup, and integration tests covering single, batch, stacked, and idempotent publishes.

### Phase 4: Landing screen `Open PR`, unattended `land = "pr"`, and docs

Complexity: medium (Bubble Tea `tea.Exec` handoff, unattended soft-fail wiring, and living docs) Risk: medium
(interactive TTY suspension and landing-flow integration)

- [x] Add `LandOpenPR` (`o` hotkey in ready view, routed through `tea.Exec`) to `internal/tui/land.go`, wire it into
      `landSession` and `implement.final.land = "pr"` (with soft-failure fallback) in `internal/cli/land.go`, and add
      TUI and CLI tests verifying `Open PR` from the landing screen while main stays on `main`, error recovery on the
      screen, and unattended soft-fail behavior.
- [x] Docs: amend `ARCHITECTURE.md` (add `publish` to the Code map and show PR publishing in the landing/overview flow),
      add the `Publish` / `Stack` terms if coined to `GLOSSARY.md`, update `docs/concepts/orchestrated-runs.md`,
      `docs/concepts/change-lifecycle.md`, `docs/reference/commands.md`, and `docs/reference/config.md`, then run
      `good-vibes docs generate` and verify `good-vibes docs lint`, `docs names`, and `docs fences`.

## Reviews

- [x] Final review: agy@gemini-4-neon-high
