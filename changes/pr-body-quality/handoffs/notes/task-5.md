## Done

- Extended `parseStandaloneCategory` in `internal/change/prbody.go` to recognize unbolded standalone category headers (`Harder:`, `What got harder:`, `Revisit:`, `What we would revisit:`, `Risk:`, `Risks:`, `Easier:`, `What got easier:`) so their bullets route to the matching section instead of gluing onto the previous bullet.
- Updated `splitBulletSummary` in `internal/change/prbody.go` to strip generic `Easier:` / `What got easier:` prefixes (bolded or plain), return `(summary, detail, collapsible)` without duplicating the summary sentence inside `<details>`, and remove the unused `summarizeText` helper.
- Updated `buildPRChanges` in `internal/change/prbody.go` to render non-collapsible items as plain `- ` Markdown bullets (grouping consecutive plain bullets into a tight list) with no `<details>` wrapper or `...` truncation.
- Added unit tests in `internal/change/prbody_test.go` covering the `pr-triage` #68 plain-text category headers and #69 zero-duplication `<details>` / plain-bullet cases, and updated existing expectations in `internal/change/prbody_test.go` and `internal/cli/prbody_test.go`.

## Deviations

- Also updated `internal/cli/prbody_test.go` because two existing single-sentence `**What got easier:**` fixtures now render as plain bullets instead of `<details>`/`<summary>` blocks.

## Open issues

None.

## Next-phase notes

Phase 3 can now implement SSH host alias resolution in `internal/gitx/permalink.go` and the `gh repo view` / `requireAbsolute` permalink fallback in `internal/cli/prbody.go` and `internal/cli/publish.go`.

## Commit

Fix PR body consequence parsing and details rendering

Plain-text standalone category headers like `Harder:` previously glued bullets onto prior items instead of routing them to `## Notes`, and `<details>` blocks duplicated their `<summary>` text or truncated long lines. Recognizing unbolded category headers, stripping summary sentences from collapsible bodies, and rendering un-splittable items as plain bullets keeps PR descriptions clean and non-redundant.
