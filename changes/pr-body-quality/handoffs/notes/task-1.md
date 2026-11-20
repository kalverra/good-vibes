## Done

- Added `"Overview"` as the first entry in `change.CloseoutSections` (`internal/change/closeout.go`), which `internal/change/done.go` already iterates to carry into ADRs between `## Decision` and `## Consequences`.
- Updated `Closeout.Sections()` to require a `mermaid` fence (`markdown.HasFence(body, "mermaid")`) in `## Overview`, reporting `"## Overview" must include a mermaid diagram visualizing the overall changes` when absent.
- Added unit tests in `internal/change/done_test.go` (`TestCloseoutSectionsRequiresOverviewMermaid`) and `internal/orchestrate/closeout_test.go` (`TestRunCloseoutRepairsMissingOverviewMermaid`) covering missing, empty, non-mermaid, and repaired `## Overview` sections.
- Updated existing close-out test fixtures in `internal/change/done_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_test.go`, `internal/cli/noinit_test.go`, and `internal/cli/cli_test.go` to include `## Overview` with a Mermaid diagram.
- Resolved pre-existing `golangci-lint` issues in `internal/publish/publish.go` (unused `trunk` parameter / `rootBase` assignment) and `internal/publish/publish_test.go` (split `TestPublish_Flows` subtests to reduce cyclomatic complexity).

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 2 should update `internal/change/closeout_guide.md`, `internal/templates/files/skills/close/SKILL.md`, `.agents/skills/gv-close/SKILL.md`, and `internal/orchestrate/prompts/closeout.md` (which still says "the four sections") to document `## Overview` and its required Mermaid diagram.

## Commit

Require Mermaid Overview section in close-out and ADR

Enforce a post-implementation Mermaid diagram in closeout.md so ADRs and PR bodies capture what actually shipped rather than relying on pre-implementation proposal diagrams.
