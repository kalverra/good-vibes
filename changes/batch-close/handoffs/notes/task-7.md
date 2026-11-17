## Done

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

- The task named only the template, the skill, and the goldens, but `TestRootAgentsBlockMatchesTemplate` requires the
  repo's own `AGENTS.md` managed block to match `internal/templates/files/agents.md`, so its close step changed too.
- The repo's installed skill copy at `.agents/skills/close/SKILL.md` changed alongside the template, matching how the
  previous close-skill edit kept both copies in sync.

## Open issues

- None. The guide is the only prose that changed; the draft behavior, `done` refusal, and landing hint were already in
  place from tasks 4 and 6.

## Next-phase notes

- Editing `closeout_guide.md` now changes both the `close` skill and the run's draft prompt. The verbatim-contains test
  in `internal/templates` fails until both skill copies repeat the guide exactly, and the golden skill needs refreshing.
- The guide's step 5 is the only place the review-and-delete-marker rule lives; the skill and the draft prompt both
  read it from there.
