---
id: adr-complexity-risk-ratings
title: Split ratings into complexity and risk
type: decision
summary: Replace `effort` with independent **complexity** and **risk** ratings, rated per phase once designed, derived as the maximum across phases for the change as a whole, and routed independently to worker and review settings.
touched:
    - .agents/skills/gv-design
    - .agents/skills/gv-propose
    - GLOSSARY.md
    - README.md
    - changes/design-accept
    - changes/doc-review
    - changes/land-batch
    - changes/publish-prs
    - changes/review-analysis
    - changes/review-prs
    - changes/shared-check-slots
    - changes/stacked-runs
    - internal/change
    - internal/check
    - internal/cli
    - internal/config
    - internal/feed
    - internal/feed/testdata
    - internal/feed/testdata/project/changes/designed-change
    - internal/feed/testdata/project/changes/running-change
    - internal/feed/testdata/project/good-vibes-worktrees/running-change/changes/running-change
    - internal/herdr/mod
    - internal/implement
    - internal/orchestrate
    - internal/runview
    - internal/runview/testdata/project/.good-vibes/worktrees/parallel-change/changes/parallel-change
    - internal/templates/files
    - internal/templates/files/skills/design
    - internal/templates/files/skills/propose
    - internal/tui
    - internal/watch
related:
    - agent-access
    - change-files
    - change-lifecycle
    - commands
    - config
    - getting-started
    - git-hooks
    - glossary
    - herdr
    - implement-sessions
    - orchestrated-runs
area: review
closed: "2026-11-20"
---

# Split ratings into complexity and risk

## Context

Today, proposals, designs, and phases carry a single `effort` rating (`easy`, `medium`, or `hard`). In practice, people
use ratings for one concrete decision: picking the right worker and reviewer combo before an orchestrated run starts.
One `effort` number breaks down in five ways:

```mermaid
flowchart LR
  Design["Design Effort: medium"] -->|"fallback for unrated phases"| Phase2["Phase 2 (inherits medium)"]
  Design -->|"picks final gate"| Final["Final gate runs on medium"]
  Phase1["Phase 1 Effort: hard"] -->|"overrides phase only"| Roster["Phase 1 gets strong agents"]
  Phase1 -.->|"ignored by final gate"| Final
```

1. **Worker difficulty and review risk are collapsed into one axis.** Implementation complexity (ambiguity, state
   machines, cross-module design) decides how strong the worker needs to be. Regression risk (blast radius, external
   side effects, hard-to-test invariants) decides how strong the reviewers and review cadence need to be. A simple
   change to a git safety check is low complexity and high risk; a tricky standalone parser with exhaustive unit tests
   is high complexity and low risk. One rating forces every run to overpay on one side or under-protect the other.
2. **The design rating does two conflicting jobs.** It acts as both the fallback for unrated phases and the rating for
   the whole change (driving status views and the final gate). Two active designs rate the change `medium` while
   containing a `hard` concurrency or state-machine phase, so their final gates run on `medium`. Another rates the
   change `hard` and leaves trailing UI and docs phases unrated, so those phases silently inherit `hard`.
3. **The word "effort" fights the rubric.** Even after rewriting the skill guidance around agent reasoning instead of
   hours or diff size, `effort` (`easy`/`medium`/`hard`) keeps pulling authors back toward counting packages and files.
4. **Middle gravity and no verifiability anchor.** Across ten active proposals, zero are rated `easy`, six are `medium`,
   and four are `hard`. `medium` absorbs nearly everything, and the rubric never asks how well deterministic checks
   catch mistakes.
5. **The reason is missing where you pick agents.** Rating reasons appear in the Herdr panel, but the start screen shows
   only the level badge, forcing a person back into the design to judge whether the prefilled lineup makes sense.

## Goals and non-goals

**Why now:** Orchestrated runs rely on ratings to prefill per-phase rosters and final gates, and `start-plan` is about
to centralize run planning in one place. Replacing `effort` right after `start-plan` lands avoids wiring a second rating
model across three packages.

**Success looks like:**

- `effort` is replaced cleanly with two orthogonal three-level axes: **complexity** (`low`, `medium`, `high`) for how
  hard the work is to implement, and **risk** (`low`, `medium`, `high`) for how costly or hard-to-catch a mistake is.
- Config maps complexity directly to worker defaults (worker role and optional round budget) and risk directly to review
  defaults (reviewers, review cadence, and final gate overrides). The two compose into each phase's lineup without
  requiring a 3x3 matrix of combo profiles. Explicit profiles, flags, and start-screen edits still win.
- A proposal carries initial `complexity` and `risk` ratings. Once a design exists, each phase states its own
  `Complexity` and `Risk` lines with separate one-line reasons, and there is no design-level fallback line.
- The change's overall complexity and risk are derived as the maximum across its phases, so status views, run-wide
  budgets, and the final gate always reflect the hardest and riskiest phase in the change.
- Skills, templates, and living docs anchor both rubrics in concrete agent failure modes and how strongly automated
  verification catches mistakes.
- Every view shows both ratings, and the start screen displays each phase's complexity and risk reasons when that phase
  is selected.

**Non-goals:**

- Keeping `effort` as a legacy alias or compatibility shim; this is a clean break.
- Inferring complexity or risk automatically from diffs, token spend, or past runs.
- Shipping opinionated default model assignments for any level; good-vibes ships the two scales, and people map them to
  their own agents.
- Per-task ratings; a phase remains the smallest unit the roster plans.
- Changing how the worker-verify-review loop executes; ratings only select settings.

## Decision

Replace `effort` with independent **complexity** and **risk** ratings, rated per phase once designed, derived as the
maximum across phases for the change as a whole, and routed independently to worker and review settings.

```mermaid
flowchart LR
  subgraph Before
    B1["Proposal or Design Effort"] --> B2["Single profile lookup"]
    B2 --> B3["Bundled worker + reviewers + cadence"]
    B1 -->|"silent inheritance"| B4["Unrated phases"]
  end
```

```mermaid
flowchart LR
  subgraph After
    A1["Each phase: Complexity + reason"] -->|"direct mapping"| A3["Phase worker & round budget"]
    A2["Each phase: Risk + reason"] -->|"direct mapping"| A4["Phase reviewers & cadence"]
    A1 -->|"max across phases"| A5["Change complexity & run budget"]
    A2 -->|"max across phases"| A6["Change risk & final gate"]
    A3 --> A7["Start screen shows combo + both reasons"]
    A4 --> A7
  end
```

Direct axis tables beat pointing each axis at named profiles or defining a 3x3 matrix of combo profiles, because worker
choices and review rigor vary independently and six small config entries compose every combination without duplicating
profile blocks. Deriving the change rating as the maximum across explicitly rated phases beats keeping a design-level
default, because it removes silent inheritance on easy phases while guaranteeing that the final gate never under-reviews
a high-risk phase. Separating `Complexity` and `Risk` onto two lines per phase beats one combined line, because a
low-complexity, high-risk phase needs distinct worker and review reasons visible on the start screen.

The `effort` rating is `medium` because replacing the rating model spans change parsing, config validation, start
planning, status views, the start screen, and the Herdr panel, requiring consistent contract tracking across those seams
without introducing concurrency or worktree-safety hazards.

This change amends `glossary` to replace the `Effort` term with `Complexity` and `Risk`, and amends `readme` to update
the key-feature summary that currently describes effort-based model routing.

## Consequences

- **Easier:** Tuning worker strength and review rigor independently via `implement.complexity` and `implement.risk`
  without duplicating profile blocks.
- **Easier:** Judging prefilled phase lineups on the TUI start screen, because each phase's `Complexity` and `Risk`
  reasons now appear directly above its task list.
- **Easier:** Keeping run-wide round budgets and the final gate aligned with the hardest and riskiest phase in a change
  rather than an under-rated design fallback.
- **Harder:** Breaking cutover — existing configs with `[implement.effort]`, unmigrated proposals with `effort:`, and
  external consumers expecting `feed` v8 (`effort*` fields) fail until updated to `complexity`/`risk` and `feed` v9.
- **Revisit:** `internal/config` cannot import `internal/change`, so valid rating levels (`low`, `medium`, `high`) are
  mirrored in both packages. If more packages need the scale, extract `Level` into a small shared leaf package.

## Alternatives considered

- **Named profile indirection or a 3x3 combo matrix:** Rejected because worker choices and review rigor vary
  independently; six direct axis tables compose every combination without duplicating profiles or inventing merge rules.
- **Design-level `Complexity:`/`Risk:` fallback:** Rejected because silent inheritance hides cheap phases inside hard
  changes and lets a `medium` design under-review a `high`-risk phase. Explicit per-phase ratings with max-across-phases
  derivation solve both.
- **Separate Go types for `Complexity` and `Risk`:** Rejected because both axes share the same three-level scale,
  parsing, badge formatting, and `MaxLevel` ranking. Sharing `change.Level` inside `change.Ratings` avoids duplicate
  helpers while struct field names keep the axes distinct.
- **Single combined rating line per phase:** Rejected because a low-complexity, high-risk phase needs separate worker
  and review reasons visible on the start screen.
- **Keeping `effort` as a compatibility alias:** Rejected in favor of a clean break so schemas, config, feed v9,
  templates, and docs stay simple.

## Implementation notes

- **Plan deviation on `--profile` with `--print` / `--no-pick`:** Dropping full profile preloading on non-interactive
  paths caused `selectInitialChoice` in `internal/orchestrate` to fall back to `"by rating"` even when `--profile` was
  passed. `selectInitialChoice` now skips `"by rating"` when `ExplicitProfile` is set and `Profiles` is nil.
- **Cutover ordering:** Removing `change.Effort` and `implement.effort` in the final phase required cleaning up
  `internal/runview`, legacy `internal/cli` tests, and `docs/reference/config.md` together so compilation and `docgen`
  checks stayed green.
- **Omitted vs. empty `reviewers = []`:** `implement.risk.<level>.reviewers = []` relies on `go-toml/v2` distinguishing
  a non-nil empty slice (explicitly verify-only) from `nil` (inherit base reviewers). Future config-merging changes must
  preserve non-nil empty slices.
- **Herdr UI verification limit:** `internal/herdr/mod/panel.js` has no automated DOM test harness; only JS syntax
  checks (`TestCheckEmbeddedMod`) and `feed` v9 golden tests run automatically.
- **No built-in model assignments:** `good-vibes` ships the two scales with commented examples only; projects must
  configure `[implement.complexity.*]` and `[implement.risk.*]` to enable rating-based routing.

## Follow-ups

None.

## Docs checked

- docs/guides/agent-access.md — still true: covers `good-vibes guide` and `skills install`/`remove` mechanics without
  describing proposal/design rating rubrics. (agy@gemini-4-neon-medium)
- docs/guides/git-hooks.md — still true: covers hook snippets and `good-vibes check` / `check --fast` invocation without
  listing individual rating check rules. (agy@gemini-4-neon-medium)
