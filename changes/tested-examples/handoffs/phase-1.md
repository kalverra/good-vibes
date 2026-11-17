# Phase 1: Phase 1: Read fences and the unchecked marker

## Done

### Task 1: Add `Doc.BodyLine` and switch the `names-path` and `names-<vocab>` findings to file lines, with a test on a doc that has front matter

- `docs.Doc` gained `BodyLine`, the 1-based file line where `Body` starts. `Load` counts it from the bytes
  `frontmatter.Split` drops, including the blank separator line.
- `names-path` and `names-<vocab>` findings now report file lines through a `fileLine(doc, bodyLine)` helper. A `Doc`
  built without `Load` (BodyLine 0) keeps the body's own numbers.
- `TestNameRulesUseFileLines` pins a `names-path` finding at file line 10 and a `names-flags` finding at file line 12 in
  a doc whose body starts at file line 8.
- `TestFileLine` covers the zero-offset case.

### Task 2: Add `markdown.Fences` with the shared `fenceLine` and the `fence-marker` lint rule for a `good-vibes:unchecked` marker with no reason or no fence below it; describe the marker in `docs/concepts/living-docs.md` and the `docs` skill in `.agents/skills` and `internal/templates/files/skills`, and refresh the skill golden file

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

### Task 1

- The design's verification says a 5-line front matter block. The test uses the six-line block a valid doc needs (four
  required fields plus both delimiters) and a blank separator, so it pins concrete file lines. The behavior under test
  is the same.

### Task 2

- The design calls `fenceLine` shared but leaves it unexported. A reader in another package has to be exported, so it is
  `markdown.FenceLine`; the generated reader imports it rather than keeping a copy.
- An indented marker (a tab or more than three spaces) and a marker inside a generated region are treated as code or
  generated output, not as a marker. The design only says the marker sits above the fence; this keeps an example from
  becoming a live opt-out.

## Open issues

### Task 1

- Only `names-path` and `names-<vocab>` use `BodyLine` so far. The fence reader and the fence check in later tasks must
  use the same `fileLine` helper (or the same arithmetic) so every doc finding counts lines alike.
- A `Doc` assembled without `Load` has `BodyLine == 0`, which `fileLine` treats as "no offset". Keep that guard if the
  helper moves.

### Task 2

- `Fence.Line` and `UncheckedMarker.Line` are body lines. Any later finding must add `Doc.BodyLine` through
  `fileLine`, or the same arithmetic, as this rule does.
- An unclosed fence's `Body` keeps the file's final newline, so its sample ends with `\n`; a closed fence's body does
  not. The fence check can send either to stdin.
- `Fences` returns fences inside generated regions with `Generated` set. The fence check must skip them; a later
  language budget should skip them too.

## Next-phase notes

### Task 1

- `markdown.Fences` does not exist yet; this task touched only `internal/docs` and its tests.
- `docs lint` and `go test ./...` are clean on this worktree.

### Task 2

- `Scan.CheckFences` can call `markdown.Fences`, filter `Generated`, `doc.Meta.Type == "decision"`, and fences with a
  `Marker`, then map a sample line `N` to `BodyLine + fence.Line + N - 1`.
- The marker rule already accepts a marker whether or not its language is configured, so phase 2 can add the config
  without changing it.
- `docs lint`, `go test ./...`, and `golangci-lint run` are clean on this worktree.

## Files touched

- `.agents/skills/docs/SKILL.md`
- `docs/concepts/living-docs.md`
- `internal/check/check_test.go`
- `internal/docs/doc.go`
- `internal/docs/docs_test.go`
- `internal/docs/fences.go`
- `internal/docs/generated/generated.go`
- `internal/docs/lint.go`
- `internal/docs/names.go`
- `internal/docs/names_internal_test.go`
- `internal/markdown/fences.go`
- `internal/markdown/fences_test.go`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 6.2s, test 39.2s, docs 1.6s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
