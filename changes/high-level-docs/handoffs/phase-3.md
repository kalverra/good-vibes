# Phase 3: Phase 3: Teach the skills and write this repo's docs

## Done

### Task 5: Update the `propose`, `design`, `implement`, and `docs` skills in `internal/templates/files/skills` and `.agents/skills` to read the high-level docs first, set `amends` only when needed, and add glossary terms as they are coined

- The `propose` skill now reads `ARCHITECTURE.md` and `GLOSSARY.md` first, passes `--amends` only when a change edits a
  guarded doc, explains the amendment in the Decision, and states the `architecture` and `glossary` thresholds.
- The `design` skill reads both docs first, uses glossary terms exactly, and tells the TODO to name a task for each
  amended high-level doc.
- The `implement` and `docs` skills add a glossary term as the work coins it, refuse to reword an existing term without
  an amending change, and keep the architecture doc in step with a moved boundary or invariant.
- Updated the four skills under `internal/templates/files/skills`, their golden copies, and this repo's
  `.agents/skills` copies.

### Task 6: Write this repo's `ARCHITECTURE.md` and `GLOSSARY.md`, run `good-vibes docs index` and `good-vibes docs lint`

- Wrote `ARCHITECTURE.md` as four diagram-led sections: overview, a layered code map, lifecycle and file-ownership
  invariants, and cross-cutting diagrams for config, harnesses, git and worktrees, and Herdr.
- Rewrote `GLOSSARY.md` with front matter and one `##` heading per term, keeping every existing term and adding the
  missing flow terms: turn, round, verify, gate, effort, tier, and the avoid lines.
- Regenerated `docs/llms.txt`; the high-level docs now lead the map under `## High-level`.
- `docs lint` and `good-vibes check` pass with no errors.

## Deviations

### Task 5

- None.

### Task 6

- The installed `good-vibes` binary predates this change and ignores `docs.high_level`, so `docs index` wrote the old
  map without the high-level group. I ran both `docs index` and `docs lint` through `go run ./cmd/good-vibes` to use
  the code in this worktree. The binary's own checks use the current build.

## Open issues

### Task 5

- The `propose` skill still differs between the two copies: `.agents/skills/propose/SKILL.md` carries the `depends_on`
  guidance the template lacks. That drift predates this change and is documented in `docs/decisions/effort-criteria.md`;
  I added the new `amends` text to both and left the drift alone.

### Task 6

- None. The repo now has both high-level docs with front matter, so the lint warning from phase 2 is gone.

## Next-phase notes

### Task 5

- The next task writes this repo's `ARCHITECTURE.md` and `GLOSSARY.md`. Follow the skill text from this task: each
  architecture section leads with a diagram, and each glossary term is a `##` heading with a definition.
- `.agents/skills` is a copy of the embedded templates written by `init`; keep the two in step when editing a skill.

### Task 6

- Every phase and task is done. The next step is the close-out, then `good-vibes done`, which folds it into an ADR.
- Keep the architecture diagrams module-level, as the doc does now, so renames inside a package do not invalidate it.
  The code map is the calibration for `max_prose_lines = 10`: each section stays well under it.

## Files touched

- `.agents/skills/design/SKILL.md`
- `.agents/skills/docs/SKILL.md`
- `.agents/skills/implement/SKILL.md`
- `.agents/skills/propose/SKILL.md`
- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/llms.txt`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/files/skills/implement/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/templates/testdata/golden/skills/design/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/implement/SKILL.md`
- `internal/templates/testdata/golden/skills/propose/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: no checks ran; skipped: lint (no matching files), test (no matching files), mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
