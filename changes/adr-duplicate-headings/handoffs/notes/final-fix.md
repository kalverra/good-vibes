## Done

- `endsWithListItem` now skips indented continuation lines up to the unindented line that starts the trailing list item, so a wrapped bullet counts as a list ending.
- `mergeHeld` still reuses `isListLine`, and two lists still join with a single newline instead of a blank line.
- A new merge case pins a wrapped bullet joined to a close-out list and asserts the continuation line directly touches the next bullet.
- `go test -race ./internal/change/`, `go run ./cmd/good-vibes fix --fast --no-checks`, and the generated-docs checks pass.

## Commit

Handle wrapped ADR list items in merges

The round-1 join only saw a list when its last line was a bullet, so the repo's wrapped bullets fell back to the MD076 blank line. Scanning past indented continuation lines makes the common merged list clean.
