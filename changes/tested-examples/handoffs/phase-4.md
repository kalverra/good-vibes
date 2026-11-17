# Phase 4: Phase 4: Pull samples from Go Example tests

## Done

### Task 7: Add `docgen example <dir> <ExampleName>` and `ExampleCodeSpans` in `internal/markdown/example_test.go`, splice it into `docs/concepts/living-docs.md` as the `example-code-spans` region with its `[docs.generated]` table, add `internal/**/example_test.go` to the `docs-generated` final check paths, and describe test-sourced regions in the same doc

- `docgen example <dir> <ExampleName>` parses a package's `_test.go` files with `go/parser`, finds the example with
  `go/doc.Examples`, and prints its body in a `go` fence followed by its expected output in a `text` fence. The body
  keeps comments, drops the outer braces and one indent level, and drops the `Output:` comment that `go/doc` already
  read. An example with no `// Output:` comment is an error.
- `ExampleCodeSpans` in `internal/markdown/example_test.go` feeds `markdown.CodeSpans` a body with a direct path, a
  wrapped span, a fenced block, and an HTML comment, then prints the spans at their line numbers. `go test
  ./internal/markdown` runs it.
- `docs/concepts/living-docs.md` has the `example-code-spans` region under `## Names in code spans` and a paragraph in
  `## Generated regions` explaining test-sourced regions.
- `good-vibes.toml` registers `[docs.generated.example-code-spans]` and adds `internal/**/example_test.go` to the
  `docs-generated` final check paths.
- Tests cover the known example, the short name without the `Example` prefix, an unknown name, bad arguments, a missing
  `Output:` comment, comments kept in the body, and an empty expected output.

## Deviations

None.

## Open issues

### Task 7

- The `go` fence holds the example's body only, so any imports it uses are implicit. The surrounding prose has to make
  the context clear; there is no import block to copy.
- `docgen example` accepts the name with or without the `Example` prefix, so both `ExampleCodeSpans` and `CodeSpans`
  work. Only the first is documented.
- An example whose output is marked `// Unordered output:` is accepted and rendered like an ordered one, because the
  doc region is prose, not a test assertion.

## Next-phase notes

### Task 7

- Phase 5 can wire the fence checks with
  `check = ["go", "run", "./tools/docgen", "sample", "toml"]` in `[docs.fences.toml]` and
  `check = ["go", "run", "./tools/docgen", "sample", "sh"]` in `[docs.fences.sh]`. No core change is needed.
- `go run ./cmd/good-vibes docs generate --check` now covers the new region; editing `ExampleCodeSpans` without
  regenerating fails it.
- `go test ./...`, `golangci-lint run ./tools/docgen/... ./internal/markdown/...`, `go run ./cmd/good-vibes docs lint`,
  `go run ./cmd/good-vibes docs generate --check`, and
  `GOOD_VIBES_HERDR_CHECK=1 go test -count=1 -run '^TestCheckEmbeddedMod$' ./internal/herdr/` are clean on this worktree.

## Files touched

- `docs/concepts/living-docs.md`
- `good-vibes.toml`
- `internal/markdown/example_test.go`
- `tools/docgen/main.go`
- `tools/docgen/main_test.go`

## Run log

- Mode: 
- Checkpoints: task-7
- Verify: verify passed: lint 2s, test 5.3s, docs 1.1s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
