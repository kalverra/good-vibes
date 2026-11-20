---
slug: pr-body-quality
run: 20261120-220217-pr-body-quality
outcome: done
generated: 2026-11-20T22:54:53Z
---

# Run summary: pr-body-quality

## Outcome

- Status: done
- Branch: pr-body-quality
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 3
- Checkpoints: 9
- Duration: 44m11s
- Cost: $—
- Fresh input tokens: 1170734
- Cache read tokens: 7750906
- Cache write tokens: 0
- Output tokens: 135293

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 9056933 | $— |

## Phases

### Phase 1: Require post-implementation Mermaid overview in close-out and ADR

Tasks:

- [x] Add `Overview` as the first required section in `change.CloseoutSections` (`internal/change/closeout.go`), require a `mermaid` fence in `Closeout.Sections()`, carry it into ADRs in `internal/change/done.go`, and update affected close-out and orchestrate tests
- [x] Update `internal/change/closeout_guide.md`, `internal/templates/files/skills/close/SKILL.md`, and `.agents/skills/gv-close/SKILL.md` to require the `## Overview` Mermaid diagram (informed by `proposal.md`) and clean `Consequences` category leads, keeping `TestCloseSkillHoldsCloseoutGuide` green
- [x] Docs: update `docs/concepts/change-lifecycle.md` to document `## Overview` in close-out and rendered ADRs

Phase totals: 3 checkpoints, 11m33s, $—, 3383783 input / 47978 output / 3054379 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `Overview` as the first required section in `change.CloseoutSections` (`internal/change/closeout.go`), require a `mermaid` fence in `Closeout.Sections()`, carry it into ADRs in `internal/change/done.go`, and update affected close-out and orchestrate tests

- Added `"Overview"` as the first entry in `change.CloseoutSections` (`internal/change/closeout.go`), which `internal/change/done.go` already iterates to carry into ADRs between `## Decision` and `## Consequences`.
- Updated `Closeout.Sections()` to require a `mermaid` fence (`markdown.HasFence(body, "mermaid")`) in `## Overview`, reporting `"## Overview" must include a mermaid diagram visualizing the overall changes` when absent.
- Added unit tests in `internal/change/done_test.go` (`TestCloseoutSectionsRequiresOverviewMermaid`) and `internal/orchestrate/closeout_test.go` (`TestRunCloseoutRepairsMissingOverviewMermaid`) covering missing, empty, non-mermaid, and repaired `## Overview` sections.
- Updated existing close-out test fixtures in `internal/change/done_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_test.go`, `internal/cli/noinit_test.go`, and `internal/cli/cli_test.go` to include `## Overview` with a Mermaid diagram.
- Resolved pre-existing `golangci-lint` issues in `internal/publish/publish.go` (unused `trunk` parameter / `rootBase` assignment) and `internal/publish/publish_test.go` (split `TestPublish_Flows` subtests to reduce cyclomatic complexity).

### Task 2: Update `internal/change/closeout_guide.md`, `internal/templates/files/skills/close/SKILL.md`, and `.agents/skills/gv-close/SKILL.md` to require the `## Overview` Mermaid diagram (informed by `proposal.md`) and clean `Consequences` category leads, keeping `TestCloseSkillHoldsCloseoutGuide` green

- Updated `internal/change/closeout_guide.md` to document `## Overview` as the first required section with a high-level `mermaid` diagram informed by `proposal.md`'s `## Decision` diagram, and to instruct concise `## Consequences` bullets with `Easier:`, `Harder:`, and `Revisit:` category leads.
- Synced `internal/templates/files/skills/close/SKILL.md` and `.agents/skills/gv-close/SKILL.md` with the updated close-out guide so `TestCloseSkillHoldsCloseoutGuide` stays green.
- Updated `internal/orchestrate/prompts/closeout.md` from "four sections" to "five sections" to match `change.CloseoutSections`.

### Task 3: Docs: update `docs/concepts/change-lifecycle.md` to document `## Overview` in close-out and rendered ADRs

- Updated `docs/concepts/change-lifecycle.md` (`## Steps` and `## Decisions`) to document `## Overview` and its required Mermaid diagram in `closeout.md` and rendered ADRs.

### Phase 2: Clean PR body rendering and diagram priority

Tasks:

- [x] Update `RenderPRBody` in `internal/change/prbody.go` to prefer Mermaid diagrams from `## Overview` (falling back to `## Decision` for older ADRs) and remove `"Touched areas"` from PR body output while leaving ADR `touched` front matter intact, with unit tests
- [x] Fix `parseConsequences` and `splitBulletSummary` in `internal/change/prbody.go` to parse plain-text standalone category headers (`Harder:`, `Revisit:`, `Easier:`, `Risks:`) and eliminate `<summary>`/`<details>` duplication (stripping the summary sentence from collapsible bodies and rendering un-splittable items as plain bullets), with unit tests covering the `pr-triage` #68 and #69 shapes

Phase totals: 2 checkpoints, 6m59s, $—, 547192 input / 8698 output / 455846 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Update `RenderPRBody` in `internal/change/prbody.go` to prefer Mermaid diagrams from `## Overview` (falling back to `## Decision` for older ADRs) and remove `"Touched areas"` from PR body output while leaving ADR `touched` front matter intact, with unit tests

- Updated `parsePRBodySource` and `RenderPRBody` in `internal/change/prbody.go` to read `## Overview` (from ADRs or active-change `closeout.md`) and prefer its Mermaid diagrams over `## Decision` (falling back to `## Decision` when `## Overview` has no `mermaid` fence).
- Removed `touched` front-matter parsing, `"Touched areas"` `<details>` block generation, `hasDetailsSummary`, and the unused `gopkg.in/yaml.v3` import from `internal/change/prbody.go` while leaving ADR `touched` front matter untouched.
- Added unit tests in `internal/change/prbody_test.go` covering `## Overview` diagram priority, `## Decision` fallback (absent or prose-only `## Overview`), active-change close-out `## Overview` priority, and `"Touched areas"` omission, and updated `internal/cli/prbody_test.go` to assert `"Touched areas"` is absent.

### Task 5: Fix `parseConsequences` and `splitBulletSummary` in `internal/change/prbody.go` to parse plain-text standalone category headers (`Harder:`, `Revisit:`, `Easier:`, `Risks:`) and eliminate `<summary>`/`<details>` duplication (stripping the summary sentence from collapsible bodies and rendering un-splittable items as plain bullets), with unit tests covering the `pr-triage` #68 and #69 shapes

- Extended `parseStandaloneCategory` in `internal/change/prbody.go` to recognize unbolded standalone category headers (`Harder:`, `What got harder:`, `Revisit:`, `What we would revisit:`, `Risk:`, `Risks:`, `Easier:`, `What got easier:`) so their bullets route to the matching section instead of gluing onto the previous bullet.
- Updated `splitBulletSummary` in `internal/change/prbody.go` to strip generic `Easier:` / `What got easier:` prefixes (bolded or plain), return `(summary, detail, collapsible)` without duplicating the summary sentence inside `<details>`, and remove the unused `summarizeText` helper.
- Updated `buildPRChanges` in `internal/change/prbody.go` to render non-collapsible items as plain `- ` Markdown bullets (grouping consecutive plain bullets into a tight list) with no `<details>` wrapper or `...` truncation.
- Added unit tests in `internal/change/prbody_test.go` covering the `pr-triage` #68 plain-text category headers and #69 zero-duplication `<details>` / plain-bullet cases, and updated existing expectations in `internal/change/prbody_test.go` and `internal/cli/prbody_test.go`.

### Phase 3: Reliable GitHub permalinks across SSH aliases and publish

Tasks:

- [x] Extend `Repo.GitHubBaseURL` in `internal/gitx/permalink.go` to resolve SSH host aliases via local `ssh -G <host>` and update `LastCommitWithPath` to use `--diff-filter=d`, with unit tests for alias resolution and deleted-file history
- [x] Update `resolvePRBodyLinksAt` in `internal/cli/prbody.go` and `renderPRForRevision` in `internal/cli/publish.go` to fall back to `gh repo view --json url` when git remote parsing fails and omit bare relative links when publishing to GitHub, with unit tests
- [x] Docs: update `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` for diagram-first PR bodies, removal of `"Touched areas"`, and SSH-alias / GitHub permalink resolution

Phase totals: 4 checkpoints, 24m57s, $—, 3960206 input / 68455 output / 3389313 cache read / 0 cache write tokens

Checkpoints: task-6, task-7, task-8, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Extend `Repo.GitHubBaseURL` in `internal/gitx/permalink.go` to resolve SSH host aliases via local `ssh -G <host>` and update `LastCommitWithPath` to use `--diff-filter=d`, with unit tests for alias resolution and deleted-file history

- Extended `Repo.GitHubBaseURL` in `internal/gitx/permalink.go` to parse SCP-style and `ssh://` remotes with non-literal hosts and resolve them locally via `ssh -G <host>`, returning `https://github.com/<owner>/<repo>` when the resolved `hostname` is `github.com`.
- Added an unexported `resolveSSHHost` field on `Repo` (`internal/gitx/gitx.go`) and `Repo.SetSSHHostResolver` (`internal/gitx/export_test.go`) for parallel-safe unit test injection.
- Updated `Repo.LastCommitWithPath` in `internal/gitx/permalink.go` to use `--diff-filter=d` instead of `--diff-filter=AM`.
- Added unit tests in `internal/gitx/permalink_test.go` covering SSH alias resolution (SCP-style, `ssh://`, case-insensitive `github.com`, non-GitHub host, lookup failure, and fast-path skip) and renamed-then-deleted file history.

### Task 7: Update `resolvePRBodyLinksAt` in `internal/cli/prbody.go` and `renderPRForRevision` in `internal/cli/publish.go` to fall back to `gh repo view --json url` when git remote parsing fails and omit bare relative links when publishing to GitHub, with unit tests

- Added `prLinkOptions` (`requireAbsolute`, `ghRepoURL`) to `resolvePRBodyLinksAt` in `internal/cli/prbody.go`, falling back to `gh repo view --json url -q .url` (`ghRepoViewURL`) when `Repo.GitHubBaseURL` returns `false` inside a git repository.
- Updated `resolvePRBodyLinksAt` to return empty `change.PRBodyLinks` when `requireAbsolute` is true and no GitHub base URL can be resolved, while preserving offline relative paths for `good-vibes pr-body`.
- Updated `renderPRForRevision` in `internal/cli/publish.go` to pass `prLinkOptions{requireAbsolute: true}` so GitHub PR bodies omit `Docs:` rather than emitting 404 relative links.
- Added unit tests in `internal/cli/prbody_internal_test.go` and `internal/cli/publish_internal_test.go` covering the `gh` fallback, `requireAbsolute` link omission, fast-path skip when `GitHubBaseURL` succeeds, and `renderPRForRevision` without a GitHub remote.

### Task 8: Docs: update `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` for diagram-first PR bodies, removal of `"Touched areas"`, and SSH-alias / GitHub permalink resolution

- Updated `docs/concepts/change-lifecycle.md` (`## Drafting a PR body`) to describe diagram-first `## Changes` rendering from `Overview` (with `Decision` fallback), removal of `"Touched areas"`, SSH host alias resolution via `ssh -G`, `gh repo view` fallback, last non-deleted commit permalinks, and `pr` omitting `Docs:` when no GitHub URL resolves.
- Updated `docs/reference/commands.md` (`### Pull requests`) to document `pr-body` section structure, `"Touched areas"` omission, SSH-alias and `gh repo view` permalink resolution, and offline vs. `pr` fallback behavior.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: close-out, repair, auto-close, and landing behavior described there matches the updated close-out contract and publish link policy without enumerating section names or remote-parsing internals. (agy@gemini-4-neon-medium)
- docs/guides/agent-access.md — still true: describes `good-vibes guide` and stub installation mechanics without duplicating the contents of `gv-close/SKILL.md`. (agy@gemini-4-neon-medium)
