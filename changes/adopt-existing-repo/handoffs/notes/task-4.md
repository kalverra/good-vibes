# Task 4 note

## Done

- `init --harness claude` and `update --harness claude` now write a managed block in `CLAUDE.md` whose body is only `@AGENTS.md`, Claude Code's import line.
- `mergeAgentsBlock` takes the file name for its error and stays the one merge path; missing files are created with only the block, hand-written `@AGENTS.md` lines are left alone, a symlink or hardlink to `AGENTS.md` is skipped, and half a block errors naming `CLAUDE.md`.
- Text outside the `CLAUDE.md` block is never rewritten, with or without `--force`; without `--harness claude` the file is untouched.
- Added CLI tests for creation, hand text, hand import, same-file symlink, incomplete block, update refresh, the second-run `unchanged` report, and the opt-in cases.
- Updated the getting-started step 1 and update section, the agent-access guide, the commands reference, and the glossary with `Managed block`.

## Deviations

The design's example notice reads `Managed by good-vibes init`; the block uses the existing versioned `managed.Stamp` notice instead, `Managed by good-vibes <version>. Edits inside this block are overwritten.` That lets `managed.NeedsWrite` compare stamps, so a second `update --harness claude` reports `unchanged` rather than rewriting the file every time.

## Open issues

- `good-vibes check` does not inspect the `CLAUDE.md` block; only `init` and `update` manage it, while `uninstall` already strips it by its markers.

## Next-phase notes

- The `gv-adopt` skill can mention that `--harness claude` adds a `CLAUDE.md` pointer to `AGENTS.md`, so Claude Code reads the flow without a second copy.

## Commit

feat(claude): Point CLAUDE.md at AGENTS.md

Claude Code reads CLAUDE.md, so a repo set up with the claude harness had no path from its instructions to the flow. Init and update now keep a managed import block there, leaving hand-written text alone.
