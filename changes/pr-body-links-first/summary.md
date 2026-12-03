---
slug: pr-body-links-first
run: 20261203-182244-pr-body-links-first
outcome: done
generated: 2026-12-03T18:47:10Z
---

# Run summary: pr-body-links-first

## Outcome

- Status: done
- Branch: pr-body-links-first
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 20m53s
- Cost: $0.67
- Fresh input tokens: 297354
- Cache read tokens: 8981278
- Cache write tokens: 92510
- Output tokens: 77654

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1296086 | $0.45 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 8152710 | $0.22 |

## Phases

### Phase 1: Lead the PR body with its links

Tasks:

- [x] Change `RenderPRBody` to prepend the Proposal, Design, and ADR line, make `buildPRLinks` return the bare line without a separator, and update the renderer tests for placement, empty links, and the trailing provenance block.
- [x] Update `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` to say the body opens with the links, not ends with them.

Phase totals: 2 checkpoints, 4m11s, $0.03, 828783 input / 8759 output / 775506 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Change `RenderPRBody` to prepend the Proposal, Design, and ADR line, make `buildPRLinks` return the bare line without a separator, and update the renderer tests for placement, empty links, and the trailing provenance block.

- `change.RenderPRBody` now opens the body with the Proposal, Design, and ADR link line, then follows with Intent, Changes, Notes, and the provenance trailers.
- Renamed `buildPRFooter` to `buildPRLinks`; it returns the bare `[Proposal](…) · [Design](…) · [ADR](…)` line with no `---` separator and no link for an empty field.
- Added renderer tests for link placement, the omitted link line when every field is empty, and the provenance trailers staying last; updated existing fixtures to the new shape.

### Task 2: Update `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` to say the body opens with the links, not ends with them.

- `docs/concepts/change-lifecycle.md` now says the PR body opens with the proposal, design, and ADR links and closes with the provenance trailers.
- `docs/reference/commands.md` describes the link line as opening the body, and says `pr` omits the links rather than a footer when no GitHub URL resolves.

### Phase 2: Resolve each link to the newest copy

Tasks:

- [x] Add live-ref resolution to `resolvePRBodyLinksAt`: prefer `ShowAt(liveRef, path)` when the local default branch is known, fall back to the remote default only for publish, then to `LastCommitWithPath`; add unit tests for live, pinned, relative, absolute-missing, and slash-branch cases.
- [x] Add end-to-end `pr-body` and `pr` tests against a bare remote with `refs/remotes/origin/HEAD` set, covering a live ADR link and pinned Proposal and Design links after close, then update the permalink wording in `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md`.

Phase totals: 3 checkpoints, 16m6s, $0.62, 8315003 input / 65951 output / 7995792 cache read / 92510 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add live-ref resolution to `resolvePRBodyLinksAt`: prefer `ShowAt(liveRef, path)` when the local default branch is known, fall back to the remote default only for publish, then to `LastCommitWithPath`; add unit tests for live, pinned, relative, absolute-missing, and slash-branch cases.

- `resolvePRBodyLinksAt` now resolves one live ref: the locally cached default branch for both `pr-body` and publish, falling back to the remote default only when publishing.
- Each document links to its live branch copy when that copy exists, then to its pinned commit, then to the existing relative-path fallback.
- Added tests for a live ADR with pinned proposal and design, pinned links with no local default, the publish-only remote fallback, a slash default branch, and an absolute path missing everywhere.
- Updated `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` to describe live-first resolution and the offline-only default branch read.

### Task 4: Add end-to-end `pr-body` and `pr` tests against a bare remote with `refs/remotes/origin/HEAD` set, covering a live ADR link and pinned Proposal and Design links after close, then update the permalink wording in `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md`.

- Added an end-to-end `pr-body` test on a bare remote with `refs/remotes/origin/HEAD` set: the ADR links to the live `main` copy, while Proposal and Design keep pinned commits after close deletes the change folder.
- Added an end-to-end `pr` test that lands a closed change on the default branch and proves the published body uses the same live ADR link and pinned Proposal and Design links through the pushed branch.
- Rewrote the remaining permalink wording in `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` to use live and pinned links.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/reference/run-state.md — not judged
