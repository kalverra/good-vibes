# Phase 3: Phase 3: Point people at the right next step

## Done

### Task 6: Replace `landSession.printDone` with `closeHint`, so the landing hint names a command or skill that exists for each close-out state

- `landSession.printDone` now prints `closeHint(dir, slug)`, which reads `changes/<slug>/closeout.md` in the main tree
  after the landing.
- The three states print the design's exact lines: a draft says to read it and delete `draft: true`, a close-out with no
  marker says `good-vibes done <slug>`, and a missing one names the close skill before `done`.
- `TestCloseHintNamesTheNextStep` pins all three lines, and `TestCloseHintNamesThingsThatExist` resolves `done` through
  the command tree and checks `templates.SkillNames()` ships `close`.
- `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` describe the hint and its three cases instead of
  the old `good-vibes close <slug>` command.

### Task 7: Update the `close` skill to hold `change.CloseoutGuide` verbatim and to say what to do with a drafted close-out: review it, fix it, delete `draft: true` once a person agrees. Update the `AGENTS.md` block's close step in `internal/templates/files/agents.md`, refresh the goldens, and run `good-vibes docs lint`

- `internal/change/closeout_guide.md` now has two steps for a drafted file: read every section against the proposal,
  design, and handoffs and fix what is wrong, then delete the `draft: true` line once a person agrees, because `done`
  refuses a draft.
- The close skill still holds `change.CloseoutGuide` verbatim, so both the `close` skill and the run's draft prompt now
  say what to do with a drafted close-out. Both skill copies (`.agents/skills/close/SKILL.md` and
  `internal/templates/files/skills/close/SKILL.md`) carry the new text.
- The `AGENTS.md` block's close step in `internal/templates/files/agents.md` says to write the close-out or read the
  draft a run left, fix it, remove any `draft: true` marker once a person agrees, and then run `good-vibes done <slug>`.
- The root `AGENTS.md` managed block matches the template, and the `agents.md` and close-skill goldens were refreshed.
- `go run ./cmd/good-vibes docs lint` passes, as do `go test ./internal/templates ./internal/change ./internal/orchestrate`.

## Deviations

### Task 6

- A read error other than a missing file is treated as the missing case. The design's table only covers exists, draft,
  and missing; the fallback is safe because writing the close-out is still the right step and `done` names the real
  error. The approach section records it.

### Task 7

- The task named only the template, the skill, and the goldens, but `TestRootAgentsBlockMatchesTemplate` requires the
  repo's own `AGENTS.md` managed block to match `internal/templates/files/agents.md`, so its close step changed too.
- The repo's installed skill copy at `.agents/skills/close/SKILL.md` changed alongside the template, matching how the
  previous close-skill edit kept both copies in sync.

## Open issues

### Task 6

- The non-interactive landing paths (`good-vibes commit --merge|--checkout`, and a configured `merge` or `checkout` that
  lands without the screen) still print no `next:` line. Only `landSession` printed the old hint, and this task changed
  only that path. A person landing from `commit` gets no hint.
- `land-batch` is a separate change with a proposal only, so nothing calls `closeHint` besides `printDone` today.

### Task 7

- None. The guide is the only prose that changed; the draft behavior, `done` refusal, and landing hint were already in
  place from tasks 4 and 6.

## Next-phase notes

### Task 6

- `closeHint(dir, slug)` needs no run and no config, so `land-batch` can call it once per slug after its landing.
- Its hint strings are what the docs quote verbatim; changing the wording means updating
  `docs/reference/commands.md` and the landing section of `docs/concepts/orchestrated-runs.md` too.

### Task 7

- Editing `closeout_guide.md` now changes both the `close` skill and the run's draft prompt. The verbatim-contains test
  in `internal/templates` fails until both skill copies repeat the guide exactly, and the golden skill needs refreshing.
- The guide's step 5 is the only place the review-and-delete-marker rule lives; the skill and the draft prompt both
  read it from there.

## Files touched

- `.agents/skills/close/SKILL.md`
- `AGENTS.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `internal/change/closeout_guide.md`
- `internal/cli/export_test.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/templates/files/agents.md`
- `internal/templates/files/skills/close/SKILL.md`
- `internal/templates/testdata/golden/agents.md`
- `internal/templates/testdata/golden/skills/close/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: test 49.2s; skipped: lint (no matching files), mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
