# Task 2 handoff

## Done

- `shouldSkipReview` now reads paths with `diffpacket.Parse(diff).Paths()`.
- Removed `diffPaths` and its `trimDiffPrefix` helper from `internal/orchestrate/session.go`, leaving `diffpacket` as
  the only diff path parser.
- The `TestShouldSkipReview` table passes unchanged, including deletes, renames, mixed test and code, docs, and the
  empty diff. Package tests and lint pass.

## Deviations

- Task 1 already added `Packet.Paths`, so this task only removed the duplicate helper and switched the caller. No design
  change.

## Open issues

- None.

## Next-phase notes

- `Packet.Paths` reads `diff --git` blocks, while the old helper also read bare `---`/`+++` headers. Every diff the
  runner passes in starts with `diff --git`, and the skip tests all use that shape. A header-only fragment would yield no
  paths, so `shouldSkipReview` returns false and the review runs rather than skipping.
- Phase 2 can parse one packet per review turn and reuse it for both the skip rule and the packet, if the flow makes
  that convenient. The current call sites parse independently.

## Commit

Share the diff path parser with the skip rule

Two parsers read the same diff text: the packet and the skip rule. Routing the skip rule through `Packet.Paths` removes
the duplicate and keeps rename, quoted-path, and prefix handling in one place.
