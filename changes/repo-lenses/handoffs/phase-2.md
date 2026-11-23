# Phase 2: Phase 2: Enforce lens sections and keep them in the ADR

## Done

### Task 3: Add `lens` findings to `check` for missing or comment-only lens sections, gated by status, with one finding for a guidance file that fails to load. Docs: add the lens rule to `docs/concepts/change-lifecycle.md`.

- `check.LoadLenses` loads the configured lenses once per check run and turns a broken guidance file into one `lens`
  finding on `good-vibes.toml`; `check.All` and the single-change CLI path both use it.
- `check.Change` and `check.Changes` take the loaded lenses. A `proposed` change needs prose in every proposal-stage
  lens section, and an `accepted` or `designed` change needs it in every design-stage lens section.
- A missing section and a section holding only HTML comments are separate errors. A section with any prose, including
  `Not relevant: why`, passes. Later statuses are not checked.
- Tested each proposal and design status gate, comment-only and multi-line-comment sections, and the one-finding rule
  for a broken guidance file across two changes.
- Added the lens rule to `docs/concepts/change-lifecycle.md`.

### Task 4: Keep extra proposal sections in the ADR in `renderADR`, with tests for a proposal with and without one. Docs: note it in `docs/concepts/change-lifecycle.md` where the ADR's contents are listed.

- `renderADR` appends every proposal `##` section outside `ProposalSections`, in document order, after Decision and
  before the close-out sections, so a lens survives `done`.
- The `Goals` alias is skipped so it is not copied a second time next to `Goals and non-goals`.
- Tested a proposal with a `## Threat model` section: the ADR keeps it and the decision type's lint stays clean. Tested
  a proposal without one: the ADR holds only the standard sections, as before.
- Noted the extra-section copy in `docs/concepts/change-lifecycle.md` where the ADR's contents are listed.

## Deviations

None.

## Open issues

### Task 3

- The extra proposal-section copy into the ADR is the next task; close-out still keeps only `ProposalSections`.
- `check` reports a broken guidance file only when it runs. `design` confirming an existing design still succeeds, as
  the phase 1 notes said.

### Task 4

- A proposal section whose heading matches a close-out section would appear twice in the ADR. Lens titles cannot
  collide with built-in names, but nothing checks them against close-out headings.

## Next-phase notes

### Task 3

- Phase 3 can reuse `lens.Load` once at run start; `LoadLenses` is check-specific because it owns the config finding,
  so `orchestrate` should call `lens.Load` directly and stop the run on error.
- Lens titles are unique enough for sections because config rejects built-in names; duplicate titles across lenses are
  still unchecked, so a repo that repeats one gets both findings on the same section.

### Task 4

- The proposal copy is config-free and stage-free: it reads the proposal body, so it carries any extra section whether
  or not it came from a lens.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/check.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 7.1s, test 56.6s, docs 1.2s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
