# Task 1 handoff

## Done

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

## Deviations

- A binary add or delete keeps its `A` or `D` status and still shows `bin` in the index count column. The design lists a
  single `Binary` status, but hiding whether a file appeared or disappeared loses more than it gains. `File.Status` is
  `Binary` only for a binary modification.
- `File.Generated`, `Classify`, and `generated.diff` are deferred to phase 2, per the design TODO split, so `Write`
  currently puts every file in `source.diff` and `files/`.

## Open issues

- Phase 2 needs a `Generated` field on `File`, a `Classifier`, and a `generated.diff` target in `Layout`. `Write` must
  keep validating every path before its first write.
- `Paths()` returns both sides of a rename, matching the old `diffPaths`, so the skip rule sees a source file renamed
  into a test path.

## Next-phase notes

- Move `diffPaths` to `Packet.Paths` in the next task. The parse order and dedupe match the existing helper.
- The index is fixed-shape, one line per file; phase 2 can append the generated reason after the path without changing
  the parser.
- Status precedence is rename, add, delete, binary, mode, modified. Revisit it only if phase 2 needs generated status
  to outrank a change kind.

## Commit

Add diff packet parser and writer

Reviewers need the diff as files instead of one long prompt. The packet package splits git's own patch output, so each
per-file patch stays byte-exact and the skip rule can share the parser in the next task.
