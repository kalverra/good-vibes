# Task 2: Read fences and the unchecked marker

## Done

- `markdown.Fences` returns every fenced block in a body with its opening line, `Lang`, `Info`, `Body`, `Generated`, and
  an optional `UncheckedMarker`; a marker with no fence below it comes back as stray. It follows CommonMark for closing
  fences, unclosed fences, list indent, and indented code.
- `FenceLine` moved out of `internal/docs/generated` into `internal/markdown` as the exported shared reader, and
  `generated.Find` now calls `markdown.FenceLine`.
- The `fence-marker` lint rule runs inside `lintDoc` with no commands. It reports a marker with no reason and a marker
  with no fence below it, at the file line through `fileLine`, at the doc's lint level.
- Tests cover the fence reader edge cases, the lint rule's two findings and its changed/untouched levels, and
  `check.Docs` running the rule in both full and fast mode.
- `docs/concepts/living-docs.md` and both `docs` skill copies describe the marker, and the skill golden file matches.

## Deviations

- The design calls `fenceLine` shared but leaves it unexported. A reader in another package has to be exported, so it is
  `markdown.FenceLine`; the generated reader imports it rather than keeping a copy.
- An indented marker (a tab or more than three spaces) and a marker inside a generated region are treated as code or
  generated output, not as a marker. The design only says the marker sits above the fence; this keeps an example from
  becoming a live opt-out.

## Open issues

- `Fence.Line` and `UncheckedMarker.Line` are body lines. Any later finding must add `Doc.BodyLine` through
  `fileLine`, or the same arithmetic, as this rule does.
- An unclosed fence's `Body` keeps the file's final newline, so its sample ends with `\n`; a closed fence's body does
  not. The fence check can send either to stdin.
- `Fences` returns fences inside generated regions with `Generated` set. The fence check must skip them; a later
  language budget should skip them too.

## Next-phase notes

- `Scan.CheckFences` can call `markdown.Fences`, filter `Generated`, `doc.Meta.Type == "decision"`, and fences with a
  `Marker`, then map a sample line `N` to `BodyLine + fence.Line + N - 1`.
- The marker rule already accepts a marker whether or not its language is configured, so phase 2 can add the config
  without changing it.
- `docs lint`, `go test ./...`, and `golangci-lint run` are clean on this worktree.
