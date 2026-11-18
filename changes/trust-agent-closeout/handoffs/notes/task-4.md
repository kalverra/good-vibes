# Task 4

## Done

- Renamed `CloseoutDrafted` (`"drafted"`) to `CloseoutWritten` (`"written"`) in `internal/orchestrate/state.go` and updated `CloseoutState` and `Run.Closeout` comments.
- Updated `CloseoutLine`, `writeCloseout` (renamed from `draftCloseout`), `closeoutRepairPrompt`, `closeoutTurn`, `runCloseout`, and related messages in `internal/orchestrate/closeout.go` and `internal/orchestrate/run.go` to render `"written"` / `"not written"`, drop `draft: true` instructions, and keep any pre-existing `closeout.md` when `!resuming`.
- Updated `internal/orchestrate/prompts/closeout.md` to instruct the worker to write `# Close-out` without `draft: true` front matter.
- Updated `internal/orchestrate/closeout_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_test.go`, and `internal/cli/cli_test.go` (`TestStatusShowsTheCloseoutState`) for `CloseoutWritten`, `"written"` / `"not written"`, and non-draft close-out fixtures.

## Deviations

None.

## Open issues

- `internal/change/closeout.go` (`CloseoutDraftKey`, `IsDraft`, `CloseoutIsDraft`) and `internal/change/done.go` (`closeoutDraftProblem`) are still present from Phase 1's deferral, and `TestDoneRefusesDraftCloseout` in `internal/cli/cli_test.go` still asserts draft refusal. Now that `internal/orchestrate` no longer calls `change.CloseoutIsDraft`, those can be removed when Phase 1/3 cleans up `internal/change` and `internal/change/closeout_guide.md`.
- `internal/change/closeout_guide.md` still mentions `draft: true` until Phase 3 updates it, so `TestRunWritesCloseout` asserts `!strings.Contains(prompt, "---\ndraft: true\n---")` rather than `"draft: true"`.

## Next-phase notes

- `internal/orchestrate` and `internal/cli` no longer reference `change.CloseoutIsDraft`.
