---
slug: publish-prs
status: proposed
created: 2026-11-13
complexity: high
risk: high
depends_on: [stacked-runs]
---

# Push finished changes and open pull requests, stacked when dependent

## Context

On a team, each change goes up as its own pull request. An orchestrated run already leaves each change on its own
branch, but the rest is manual. Pushing and opening a pull request are listed as limits of the run. After a batch of
four runs, the person replays each branch, pushes it, and opens each PR by hand, copying the title and summary from the
proposal.

With `stacked-runs`, dependent changes sit on top of each other's branches. Their PRs must form a stack: each one based
on its dependency's branch, so a reviewer sees only that change's diff. Done by hand, a PR is easily opened against
`main`, and its diff then repeats every change under it.

```mermaid
flowchart LR
  R[run finishes] --> C[commit / replay branch]
  C --> P[git push by hand]
  P --> O[open PR by hand<br/>copy title + summary]
  O -.->|dependent change| X[pick the right base<br/>by hand]
```

## Goals and non-goals

**Why now:** stacked runs make dependent branches normal, and stacked PRs are the only sane way to review them. Doing
this by hand is slow and easy to get wrong.

**Success looks like:**

- With PRs turned on, a run that finishes with an approved final gate pushes its branch and opens a PR with no person in
  the loop.
- A change that ran on its dependency's branch opens a PR stacked on that dependency's PR. A chain of three changes
  becomes a stack of three PRs, bottom first.
- A batch of finished runs can also be published in one command, in dependency order, for a person who wants to look
  before anything leaves the machine.
- The PR title and body come from the proposal and the run summary, so reviewers get the why and what the run did.
- Running it again updates the branch and the existing PR. It never opens a duplicate or overwrites commits it did not
  write.
- GitHub works first. Other providers can be added later behind the same seam without touching the run loop.
- A failure to push or open a PR leaves the work on its branch, says what failed, and never fails the run.

**Non-goals:**

- Providers other than GitHub in this change. The seam exists; the GitLab and similar adapters come later.
- Merging PRs, watching CI, or replying to review comments.
- Restacking after review fixes on a lower PR. The stack tooling does that; good-vibes does not drive it.
- Storing tokens or handling login. The provider's own CLI owns auth.
- Landing onto one branch. That is `land-batch`.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[run A ends] --> BB[branch A]
    B2[run B ends<br/>on A's branch] --> BB2[branch B]
    BB & BB2 -.->|by hand| BP[PRs, bases<br/>picked by hand]
  end
  subgraph After
    A1[run A ends] --> PA[push + PR A<br/>base: main]:::new
    A2[run B ends<br/>on A's branch] --> PB[push + PR B<br/>stacked on A]:::new
    PA --> S[(PR stack<br/>main ← A ← B)]
    PB --> S
  end
  classDef new stroke-width:3px
```

Add a small provider seam: publish a branch, and open or update its PR on a given base, as part of a stack or alone. The
first adapter drives GitHub through its own CLI and GitHub's stack extension, `gh stack`, so good-vibes never handles
credentials and stacks behave the way GitHub's tools expect. Landing gains a PR option next to merge and checkout. A run
set to it publishes when its final gate approves, and a standalone command publishes a list of finished changes in
dependency order. Publishing is off until a project turns it on, because it is an outward action that cannot be taken
back.

**Why this way.** A configured shell command, as `land-batch` first suggested, pushes stack bases, PR bodies, and
idempotent updates onto every project to script. A built-in GitHub API client means owning tokens and auth. Driving the
provider's CLI behind a seam keeps auth out of good-vibes, follows "code runs the deterministic process", and leaves
room for `glab` and similar adapters. Using GitHub's stack extension avoids reinventing stack bookkeeping.

**Why `hard`.** It takes an outward action that cannot be undone, so it needs exact rules for when to publish, what to
push, and how to retry after a partial failure without duplicates or force-pushing over someone's commits. It also ties
into run states, branch replay, and stacked branch bases from `stacked-runs`.
