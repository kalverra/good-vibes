# Phase 1: Phase 1: Build diff packets

## Done

### Task 1: Add `internal/diffpacket` with `Parse`, `Paths`, `Index`, and `Write` (index.md, source.diff, files/), covering add, modify, delete, rename, mode-only, binary, spaced and nested paths, plus path-safety refusal. Test it against real `git diff` output in a temp repo: each patch equals `git diff -- <path>`, joined patches equal the full diff, and counts match `--numstat`. Add **Diff packet** to `GLOSSARY.md` near `Reviewer`.

- Added `internal/diffpacket` with `Parse`, `Packet.Paths`, `Packet.Index`, and `Packet.Write`.
- `Parse` covers adds, modifies, deletes, pure and edited renames, mode-only changes, binary files, and spaced or nested
  paths. A mode change that also edits content stays `Modified`. It handles git's `c/` and `i/` mnemonic prefixes, the
  tab git appends to a spaced `---`/`+++` path, and C-quoted paths.
- `Write` lays out `index.md`, `source.diff`, and `files/<repo path>.patch`, and refuses an absolute or `..` path before
  writing anything.
- A git-backed test builds the full fixture in a temp repo and checks each per-file patch against
  `git diff --cached -- <paths>`, the joined patches against the full diff, counts against `--numstat`, and the written
  layout.
- Added **Diff packet** to `GLOSSARY.md` next to **Reviewer**.

### Task 2: Move `diffPaths` from `internal/orchestrate/session.go` to `Packet.Paths()` and make `shouldSkipReview` use it; the existing skip-rule tests pass unchanged.

- `shouldSkipReview` now reads paths with `diffpacket.Parse(diff).Paths()`.
- Removed `diffPaths` and its `trimDiffPrefix` helper from `internal/orchestrate/session.go`, leaving `diffpacket` as
  the only diff path parser.
- The `TestShouldSkipReview` table passes unchanged, including deletes, renames, mixed test and code, docs, and the
  empty diff. Package tests and lint pass.

## Deviations

### Task 1

- A binary add or delete keeps its `A` or `D` status and still shows `bin` in the index count column. The design lists a
  single `Binary` status, but hiding whether a file appeared or disappeared loses more than it gains. `File.Status` is
  `Binary` only for a binary modification.
- `File.Generated`, `Classify`, and `generated.diff` are deferred to phase 2, per the design TODO split, so `Write`
  currently puts every file in `source.diff` and `files/`.

### Task 2

- Task 1 already added `Packet.Paths`, so this task only removed the duplicate helper and switched the caller. No design
  change.

## Open issues

### Task 1

- Phase 2 needs a `Generated` field on `File`, a `Classifier`, and a `generated.diff` target in `Layout`. `Write` must
  keep validating every path before its first write.
- `Paths()` returns both sides of a rename, matching the old `diffPaths`, so the skip rule sees a source file renamed
  into a test path.

### Task 2

- None.

## Next-phase notes

### Task 1

- Move `diffPaths` to `Packet.Paths` in the next task. The parse order and dedupe match the existing helper.
- The index is fixed-shape, one line per file; phase 2 can append the generated reason after the path without changing
  the parser.
- Status precedence is rename, add, delete, binary, mode, modified. Revisit it only if phase 2 needs generated status
  to outrank a change kind.

### Task 2

- `Packet.Paths` reads `diff --git` blocks, while the old helper also read bare `---`/`+++` headers. Every diff the
  runner passes in starts with `diff --git`, and the skip tests all use that shape. A header-only fragment would yield no
  paths, so `shouldSkipReview` returns false and the review runs rather than skipping.
- Phase 2 can parse one packet per review turn and reuse it for both the skip rule and the packet, if the flow makes
  that convenient. The current call sites parse independently.

## Files touched

- `GLOSSARY.md`
- `internal/diffpacket/diffpacket.go`
- `internal/diffpacket/diffpacket_test.go`
- `internal/orchestrate/session.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 6.2s, test 57.2s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
