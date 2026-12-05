# Phase 3: Phase 3: Point Claude at the flow and add the gv-adopt skill

## Done

### Task 4: With `--harness claude`, have `init` and `update` add the `@AGENTS.md` managed block to `CLAUDE.md` through a file-parameterized `mergeAgentsBlock`, covering the missing, same-file, hand-import, and incomplete-block cases. Update `docs/guides/getting-started.md` step 1 and `docs/guides/agent-access.md`, and add the glossary term `Managed block`.

- `init --harness claude` and `update --harness claude` now write a managed block in `CLAUDE.md` whose body is only `@AGENTS.md`, Claude Code's import line.
- `mergeAgentsBlock` takes the file name for its error and stays the one merge path; missing files are created with only the block, hand-written `@AGENTS.md` lines are left alone, a symlink or hardlink to `AGENTS.md` is skipped, and half a block errors naming `CLAUDE.md`.
- Text outside the `CLAUDE.md` block is never rewritten, with or without `--force`; without `--harness claude` the file is untouched.
- Added CLI tests for creation, hand text, hand import, same-file symlink, incomplete block, update refresh, the second-run `unchanged` report, and the opt-in cases.
- Updated the getting-started step 1 and update section, the agent-access guide, the commands reference, and the glossary with `Managed block`.

### Task 5: Add the `gv-adopt` skill template, end `gv-configure` with a pointer to it, refresh this repo's `.agents/skills/` copies, and update golden and init tests. Add an "Adopt an existing repo" section to `docs/guides/getting-started.md`.

- Added the embedded `gv-adopt` skill. It walks `gv-configure`, the starter high-level fill committed in one commit, `docs adopt --dry-run`, `docs adopt`, reviewing the guesses, `docs index`, `docs lint`, and `check`.
- Ended `gv-configure` with a pointer to `gv-adopt` for a repo that already has code or docs.
- Refreshed this repo's `.agents/skills/` copies through `good-vibes update`; `gv-adopt` was created and `gv-configure` gained the new pointer.
- Added an "Adopt an existing repo" section to the getting-started guide and listed `gv-adopt` in the agent-access skill list, the CLI reference prose, and the regenerated commands reference.
- Added template tests for the adopt flow and the configure pointer, and updated the init, skills-count, and managed-copy count assertions.

## Deviations

### Task 4

The design's example notice reads `Managed by good-vibes init`; the block uses the existing versioned `managed.Stamp` notice instead, `Managed by good-vibes <version>. Edits inside this block are overwritten.` That lets `managed.NeedsWrite` compare stamps, so a second `update --harness claude` reports `unchanged` rather than rewriting the file every time.

### Task 5

- Added `amends: [glossary]` to the accepted proposal. Tasks 1 and 4 edit `GLOSSARY.md` ("Starter doc", "Managed copy", and "Managed block"), but the proposal did not declare it, so `good-vibes check adopt-existing-repo` failed the high-level guard. The design expects that check to pass.
- There is no separate golden file for skills. The template-wide skill loops plus a new `TestAdoptSkillWalksAdoptionFlow` cover `gv-adopt`, so the design's "golden tests cover gv-adopt" is met without a new golden fixture.

## Open issues

### Task 4

- `good-vibes check` does not inspect the `CLAUDE.md` block; only `init` and `update` manage it, while `uninstall` already strips it by its markers.

### Task 5

- `README.md` still tells an existing repo to run `docs index` once docs carry front matter and does not name `gv-adopt`. Changing it needs a change that lists `readme` in `amends`; this change declares only `glossary`.
- ADRs under `docs/decisions/` still say "nine skills" where they describe the state at the time. They are history and were left alone.

## Next-phase notes

### Task 4

- The `gv-adopt` skill can mention that `--harness claude` adds a `CLAUDE.md` pointer to `AGENTS.md`, so Claude Code reads the flow without a second copy.

### Task 5

- The root-discovery task makes `good-vibes check` work from `changes/`, which is the directory the adopt flow creates. No skill text change is needed for that.
- If a later change updates `README.md`, reuse the same adopt order and add `readme` to its `amends` list.

## Files touched

- `.agents/skills/gv-adopt/SKILL.md`
- `.agents/skills/gv-configure/SKILL.md`
- `GLOSSARY.md`
- `docs/guides/agent-access.md`
- `docs/guides/getting-started.md`
- `docs/reference/commands.md`
- `internal/check/check_test.go`
- `internal/cli/claude_test.go`
- `internal/cli/cli_test.go`
- `internal/cli/init.go`
- `internal/cli/reference.go`
- `internal/cli/skills_test.go`
- `internal/managed/managed.go`
- `internal/templates/files/skills/adopt/SKILL.md`
- `internal/templates/files/skills/configure/SKILL.md`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: gv-fix 300ms, lint 2.5s, markdown 100ms, test 32.8s, test-runs 1m59.4s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
