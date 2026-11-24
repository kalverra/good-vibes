# Task 4 notes

## Done

- Rewrote the `### Lenses` diagram in `ARCHITECTURE.md` so `lens` shows `Load -> Set` and its three answers: `Sections`, `Unfilled`, and `ReviewGuidance`.
- Each stage edge now names its question: what sections the stage adds, whether each lens section is filled, and what guidance reviewers get.
- The check edge records that the status gate and the `Gap`-to-finding mapping stay in `check`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `docs/concepts/change-lifecycle.md` and `docs/reference/config.md` describe lens behavior but still read correctly; only `ARCHITECTURE.md` named the old `For` API.

## Commit

Diagram lens as a Set with three stage answers

The architecture diagram still showed a bare `Load`/`For` leaf, which hid that the lens package now owns each stage's answer. Naming the questions on the edges shows where the status gate and finding policy still live.
