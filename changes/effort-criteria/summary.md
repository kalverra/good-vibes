---
slug: effort-criteria
run: 20261107-164953-effort-criteria
outcome: done
generated: 2026-11-07T16:55:44Z
---

# Run summary: effort-criteria

## Outcome

- Status: done
- Branch: effort-criteria
- Final verdict: opencode:top approved (blockers: 0, nits: 4)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 2
- Duration: 4m34s
- Cost: $0.19
- Input tokens: 2126384
- Output tokens: 23963
- Cache read tokens: 1605190

## Phases

### Phase 1: Add the reasoning and context rubric to skills, templates, and docs

Tasks:

- [x] Update `internal/templates/files/skills/propose/SKILL.md`, `internal/templates/files/skills/design/SKILL.md`,
      `internal/templates/files/proposal.md`, `internal/templates/files/design.md`, their golden copies under
      `internal/templates/testdata/golden/`, and `.agents/skills/{propose,design}/SKILL.md` to define `easy`, `medium`,
      and `hard` by agent reasoning depth and context breadth rather than time or code volume, and verify with
      `go test ./internal/templates/...`.
- [x] Docs: update `docs/concepts/change-lifecycle.md` and `docs/concepts/orchestrated-runs.md` to document the effort
      rubric and replace volume-based rating examples with reasoning-and-context examples.

Phase totals: 2 checkpoints, 4m34s, $0.19, 2126384 input / 23963 output / 1605190 cache tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

- Defined `easy`, `medium`, and `hard` by agent reasoning depth and context breadth in the `propose` and `design`
  skills, in both `internal/templates/files/skills/` and this repo's `.agents/skills/` copies.
- `propose` now says the rating drives `[implement.effort]` model routing, lists the three levels, and requires the
  Decision justification to name reasoning and context demands instead of files, lines, or human hours.
- `design` now carries the same rubric and tells the author to give a phase its own `Effort:` line when its cognitive
  load or context scope differs from the design.
- Added the same reminder to the scaffold comments in `internal/templates/files/proposal.md` and `design.md`.
- Matched every embedded template change in `internal/templates/testdata/golden/`.
- Rewrote `docs/concepts/change-lifecycle.md#effort-ratings` around the rubric, with reasoning-and-context examples
  (`subtle state-machine invariants across resume and lanes`, `follows the existing front-matter parser in one package`)
  in place of volume-based ones. Updated `docs/concepts/orchestrated-runs.md` so the rating prose explains the rubric
  and why it ranks above `implement.profile`.
- `go test ./internal/templates/...` and `good-vibes docs lint` pass. `good-vibes check effort-criteria` reports no
  errors.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open blockers: none

## Open nits

### final review

- The rubric now lives in six copies (two skills, their goldens and repo copies, plus two docs pages) and already
  diverges slightly: the `design` skill says "one or a few files" while the `propose` skill says "a few files", and the
  `design` skill omits the "fast or mid-tier / capable / frontier model" sentence that the `propose` skill and
  `docs/concepts/change-lifecycle.md` carry. The phase handoff says these copies "should stay worded the same"; either
  pick one authoritative wording or add a consistency check so the routing instructions cannot drift.
- The change's own justifications still lean on the framing the new rubric rules out. The design's
  `Effort: easy (updates skill text, template comments, goldens, and docs within existing seams, with no new control flow)`
  and the proposal Decision sentence ("updates only skill instructions, template comments, and docs") list file classes
  instead of naming the reasoning depth and context breadth. Reword them to the new vocabulary, for example "prose-only
  edits inside existing templates; no new state or logic to hold in context".
- Stale difficulty framing remains outside the files this phase touched: `internal/change/effort.go` still documents
  `Effort` as "how hard a change or phase is", `docs/guides/getting-started.md` still says run settings follow the
  change's "difficulty", and test fixtures still carry volume-based reasons (`internal/runview/testdata/.../design.md`
  "the store rewrite touches every query", `internal/cli/implement_test.go` "the API rewrite touches every handler").
  Align the comment and guide with the rubric, or mark the fixtures as examples of the old style.
- The design's Verification section says to confirm `.agents/skills/propose/SKILL.md` and
  `.agents/skills/design/SKILL.md` match the embedded templates, but the `propose` repo copy already carries extra
  `depends_on` guidance from an earlier change, so that check cannot pass as written. The handoff documents the drift;
  either drop the check or resolve the drift so the documented verification matches reality.
