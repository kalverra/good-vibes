---
id: adr-publish-prs
title: Push finished changes and open pull requests, stacked when dependent
type: decision
summary: Push finished changes and open pull requests, stacked when dependent
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - good-vibes.toml
    - internal/change
    - internal/cli
    - internal/config
    - internal/gitx
    - internal/orchestrate
    - internal/publish
    - internal/tui
related:
    - architecture
    - change-lifecycle
    - commands
    - config
    - glossary
    - herdr
    - implement-sessions
    - orchestrated-runs
area: release
closed: "2026-11-13"
---

# Push finished changes and open pull requests, stacked when dependent

## Context

On a team, each change goes up as its own pull request. An orchestrated run already closes the change into an ADR
(`auto-close`), lets you pick commit grouping and sign every commit on the landing screen, and `good-vibes pr-body`
already drafts a concise Markdown PR description deterministically. Yet the last mile is still manual: after signing on
the landing screen, you exit, run `good-vibes pr-body`, push the branch, and open the PR by hand.

When a change is built on top of another change's branch—either by checking out a finished branch before starting the
next run, or later through `stacked-runs`—their PRs must form a stack, each based on the branch below it so a reviewer
sees only that change's diff. Done by hand across a chain of branches, a PR is easily opened against `main`, repeating
every change under it.

```mermaid
flowchart LR
  R[run finishes + auto-closes] --> S[landing screen: group + sign]
  S -.->|by hand| B[good-vibes pr-body]
  B -.->|by hand| P[git push]
  P -.->|by hand| O[open PR + pick base]
```

## Goals and non-goals

**Why now:** `auto-close`, landing-screen signing, and `pr-body` already handle every step up to pushing the branch.
Automating PR creation removes the last manual commands after every run and lets stacked branches publish cleanly
without waiting on automated dependent-run scheduling.

**Success looks like:**

- The landing screen offers an **Open PR** action alongside merge, switch, keep, grouping, and sign: after grouping and
  signing commits, one keypress pushes the branch and opens (or updates) its PR without running `pr-body` or `gh` by
  hand.
- A standalone command publishes one finished change or a batch in dependency order for people who want to inspect
  before anything leaves the machine, and an optional landing setting lets an approved run publish automatically when
  configured.
- New PRs open as **drafts by default** (`draft = true`), configurable in project or user settings and overridable per
  invocation.
- The PR title comes from the ADR (or proposal) heading and the PR body comes from the existing deterministic `pr-body`
  renderer, including GitHub permalinks to the proposal, design, and ADR.
- A run records its base branch name at start so a change branched off another change's branch opens a PR stacked on
  that base PR (and works seamlessly when `stacked-runs` automates branching later). A chain of three stacked changes
  becomes a stack of three PRs, bottom first.
- Running publish again updates the remote branch and existing PR in place. It never opens a duplicate or overwrites
  commits it did not write.
- Publishing cleans up local checkpoint refs once the branch is pushed while keeping the local branch intact for review
  follow-ups.
- GitHub works first behind a small provider seam so other providers can be added later without touching the run loop or
  landing screen.
- A failure to push or open a PR leaves the work intact on its branch, says what failed, and never fails the run.

**Non-goals:**

- Providers other than GitHub in this change. The seam exists; GitLab and similar adapters come later.
- Automatically waiting on or starting dependent runs on top of an unlanded dependency branch. That is `stacked-runs`.
- Merging PRs, watching CI, or replying to review comments.
- Restacking after review fixes on a lower PR. The stack tooling does that; good-vibes does not drive it.
- Storing tokens or handling login. The provider's own CLI owns auth.
- Changing the `pr-body` template or rendering rules.
- Landing onto one local branch. That is `land-batch`.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[run A ends + signs] -.->|by hand| BP[pr-body + push + PR A]
    B2[run B on A's branch] -.->|by hand| BP2[pr-body + push + PR B<br/>base picked by hand]
  end
  subgraph After
    A1[run A ends + auto-closes] --> L1[landing screen Open PR<br/>or publish command]:::new
    A2[run B on A's branch] --> L2[landing screen Open PR<br/>or batch publish]:::new
    L1 -->|pr-body + draft default| PA[push + draft PR A<br/>base: main]:::new
    L2 -->|pr-body + draft default| PB[push + draft PR B<br/>stacked on A]:::new
    PA --> S[(PR stack<br/>main ← A ← B)]
    PB --> S
  end
  classDef new stroke-width:3px
```

Add a small provider seam: push a branch and open or update its PR on a given base, alone or as part of a stack, filling
the body with the existing deterministic `pr-body` renderer and opening new PRs as drafts by default (`draft = true`,
configurable). Record each run's base branch name alongside its base commit so stacked branches are detected without
requiring `stacked-runs`. The first adapter drives GitHub through `gh` and `gh stack`, keeping credentials and stack
bookkeeping outside good-vibes. Expose publishing in three places: an **Open PR** action on the landing screen (right
after grouping and signing), a standalone command for one change or an ordered batch, and an opt-in landing setting for
unattended runs (off by default because pushing is an outward action).

**Why this way.** A configured shell hook pushes stack bases, PR bodies, draft flags, and idempotent updates onto every
project to script. A built-in GitHub API client forces good-vibes to own tokens and auth. Driving `gh` and `gh stack`
behind a small seam reuses the existing zero-LLM `pr-body` renderer, puts PR creation right beside signing on the
landing screen, and makes one-keypress publishing safe by defaulting to draft PRs. Recording the base branch directly on
a run decouples stacked PR publishing from `stacked-runs` while giving `stacked-runs` the exact seam it needs later.

**Why `high` complexity / `high` risk.** It takes outward git and remote actions that cannot be undone, so it needs
exact rules for pushing, idempotent PR updates, retrying after partial failure without duplicates or unsafe
force-pushes, suspending the landing screen for interactive push or CLI prompts, and coordinating closed branches and
stacked bases via `gh` and `gh stack`.

**Why `amends`.** `architecture` needs an update to add the `publish` provider package to the code map and show PR
publishing beside merge and checkout in the landing flow.

## Consequences

- Publishing finished changes is now a single keypress (`o`) on the landing screen, a standalone `good-vibes pr` run
  (for one change or a dependency-ordered stack), or an opt-in unattended step (`implement.final.land = "pr"`).
- Recording `BaseBranch` on each run decouples stacked PR publishing from automated dependent-run scheduling while
  giving `stacked-runs` the exact field it will populate later.
- Keeping `internal/publish` free of internal package imports via `GitRepo`, `Provider`, and callbacks makes push
  safety, ancestor walking, and stack planning deterministic to test without live remotes.
- Post-run state now persists `PublishedHead` and `PR` in `run.json`, and publishing is an outward side effect that
  cannot be rolled back automatically if a later change in a batch fails; partial runs rely on per-change state
  persistence and idempotent re-runs.
- PR body rendering now splits into a disk/`HEAD` path (`pr-body`) and a pushed-revision path (`ShowAt` and
  `LastCommitWithPath`) so landing-screen publishes resolve ADR bodies and GitHub permalinks from `run.Branch` while the
  main checkout stays on `main`.
- `docs/reference/commands.md` and `docs/reference/config.md` required line-budget overrides (`820` lines for config) to
  hold the new command and `[publish]` reference entries; splitting reference docs by topic may be needed as more
  commands are added.

## Alternatives considered

- **Configured shell hook:** Would force every project to script stack base detection, PR body rendering, draft flags,
  and idempotent updates. Rejected in favor of a built-in provider seam.
- **Using `gh stack submit --auto` with local stack tracking:** Requires local `gh stack` tracking state, writes generic
  titles and bodies that would need a second `gh pr edit` pass, and pushes branches itself—bypassing the `PublishedHead`
  force-push guard. Rejected in favor of `gh pr create`/`edit` plus `gh stack link <base> <pr-url>...`.
- **Direct GitHub REST/GraphQL client:** Would force `good-vibes` to store tokens, handle enterprise host auth, and
  track stack API changes. Rejected in favor of driving `gh` so auth stays outside `good-vibes`.
- **Waiting on `stacked-runs` before supporting stacked PRs:** Rejected; recording `BaseBranch` at run start lets
  manually stacked branches publish as a stack now and plugs into `stacked-runs` later.
- **Falling back to `gh` inside `gitx.DefaultBranch`:** The design suggested falling back to `gh` when
  `refs/remotes/<remote>/HEAD` is unset. Instead, `gitx.DefaultBranch` queries `git ls-remote --symref <remote> HEAD`
  before falling back to `"main"`, keeping `internal/gitx` purely git-based.

## Implementation notes

- **Plan deviations:**
  - `gitx.DefaultBranch` uses `git ls-remote --symref` instead of shelling out to `gh`.
  - `publish.ResolveBaseLocal` shares `resolveBasePrefix` with `publish.Plan` (backed by `gitx.Repo.LocalDefaultBranch`)
    so landing-screen labels match publish planning without making network calls before the screen opens.
- **Limits:**
  - Stack linking requires `gh stack` to be installed and GitHub Stacks enabled on the repository; when unavailable
    (missing or exit code `9`), `good-vibes` warns and leaves the PRs open with chained `--base` branches.
  - Publishing a child branch whose parent is unpushed and omitted from the batch is refused rather than opening a PR
    against trunk with duplicate commits.
  - Re-publishing after foreign commits land on the remote branch is refused whenever the remote tip no longer matches
    `PublishedHead`.
  - `UpdatePR` preserves an existing PR's draft or ready state rather than flipping it on re-publish, so `--ready` does
    not promote an already-open draft PR.
  - `good-vibes` does not restack child branches after review fixes land on a lower PR.
  - Only GitHub is implemented behind `publish.Provider`.

## Follow-ups

- **Non-GitHub `publish.Provider` adapters:** Implement GitLab (`glab`) or Forgejo/Gitea adapters behind
  `publish.Provider`.
- **Automated dependent runs (`stacked-runs`):** Start dependent runs on top of an unlanded dependency's branch and set
  `run.BaseBranch` automatically.
- **Draft-to-ready promotion on re-publish:** Support promoting existing draft PRs (or an entire stack) to ready via
  `gh pr ready` when `--ready` is passed on re-publish.
- **Restacking after lower-PR review fixes:** Decide whether `good-vibes` should detect updated parent PRs and offer a
  restack-and-republish flow or leave rebasing to `gh stack`.

## Docs checked

- docs/concepts/implement-sessions.md — still true: covers single-phase interactive `implement` sessions, the start
  screen, and harness/model discovery; does not describe the post-run landing screen. (agy@gemini-4-neon-high)
- docs/guides/herdr.md — still true: covers the Herdr desktop panel, multiplexer sidebar, and agent runner; does not
  describe the post-run landing screen or PR publishing. (agy@gemini-4-neon-high)
