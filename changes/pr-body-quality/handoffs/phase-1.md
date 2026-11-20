# Phase 1: Phase 1: Require post-implementation Mermaid overview in close-out and ADR

## Done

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

## Deviations

### Task 2

- Also updated `internal/orchestrate/prompts/closeout.md` ("four sections" -> "five sections") as noted in Task 1's next-phase notes.

## Open issues

None.

## Next-phase notes

### Task 1

Task 2 should update `internal/change/closeout_guide.md`, `internal/templates/files/skills/close/SKILL.md`, `.agents/skills/gv-close/SKILL.md`, and `internal/orchestrate/prompts/closeout.md` (which still says "the four sections") to document `## Overview` and its required Mermaid diagram.

### Task 3

Phase 2 can now update `internal/change/prbody.go` to prefer `## Overview` Mermaid diagrams, drop `"Touched areas"`, and clean up `## Changes` and `## Notes` bullet formatting.

## Files touched

- `.agents/skills/gv-close/SKILL.md`
- `docs/concepts/change-lifecycle.md`
- `internal/change/closeout.go`
- `internal/change/closeout_guide.md`
- `internal/change/done_test.go`
- `internal/cli/cli_test.go`
- `internal/cli/implement_test.go`
- `internal/cli/noinit_test.go`
- `internal/cli/publish.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/prompts/closeout.md`
- `internal/orchestrate/run_test.go`
- `internal/publish/publish.go`
- `internal/publish/publish_test.go`
- `internal/templates/files/skills/close/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: docs 2.7s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 1
