# Task 3 note

## Done

- Cut `ARCHITECTURE.md` prose from 907 words to 514, under the design's 550 target, while leaving every heading and
  diagram untouched.
- Each section now states only the rules a diagram cannot draw: entry and flow keeps `cli`, `check`/`fix`, `closing`,
  and `upgrade`; invariants keeps every ownership rule, the `done` gate, run worktree truth, and the amends guard.
- Dropped ship's steps, publish's forge links, pre-check timing, the blocker and hold paragraph, interview and template
  detail, review-standards stacking, sync mechanics, and the Herdr banner actions.
- Linked the orchestrator loop to [orchestrated runs](docs/concepts/orchestrated-runs.md), the lens sections to
  [change lifecycle](docs/concepts/change-lifecycle.md#lenses), and kept the [Herdr](docs/guides/herdr.md) link.
- `good-vibes docs lint` reports no finding on `ARCHITECTURE.md`; `rumdl` finds no issue.

## Deviations

- The design's Lenses row says to link `docs/concepts/change-lifecycle.md`; the link points at its `#lenses` anchor,
  which is the section that owns the fact.
- The Entry and flow paragraph keeps one clause on `tui` rendering the landing screen, because it is what makes `cli`
  holding no landing state mean something.

## Open issues

- The longest section is Invariants at 9 prose lines, so the `max_prose_lines = 10` cap in Task 4 will pass as written.
- `docs lint` still warns about two pre-existing issues outside this change: `docs/decisions/release/build-version.md`
  has a 38-character summary, and the `orchestration` ADR area holds 27 live ADRs over its 25 cap.
- A reviewer should confirm the dropped Herdr banner/Open/Resume detail still lives in `docs/guides/herdr.md`, and the
  dropped pre-check and ship steps still live in the orchestrated-runs concept and reference docs.

## Next-phase notes

- Task 4 only needs the `[docs.high_level.architecture]` table: set `max_prose_lines = 10` and rewrite the comment above
  it. No prose work remains in `ARCHITECTURE.md`.

## Commit

docs(architecture): trim prose to a map

The architecture doc restated what its diagrams and guides already own, so it read like a manual instead of a map. Each
section now carries only the rules a diagram cannot draw and points at the concept or guide that owns the rest.
