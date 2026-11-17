# Task 1: Read fences and the unchecked marker (first task only)

## Done

- `docs.Doc` gained `BodyLine`, the 1-based file line where `Body` starts. `Load` counts it from the bytes
  `frontmatter.Split` drops, including the blank separator line.
- `names-path` and `names-<vocab>` findings now report file lines through a `fileLine(doc, bodyLine)` helper. A `Doc`
  built without `Load` (BodyLine 0) keeps the body's own numbers.
- `TestNameRulesUseFileLines` pins a `names-path` finding at file line 10 and a `names-flags` finding at file line 12 in
  a doc whose body starts at file line 8.
- `TestFileLine` covers the zero-offset case.

## Deviations

- The design's verification says a 5-line front matter block. The test uses the six-line block a valid doc needs (four
  required fields plus both delimiters) and a blank separator, so it pins concrete file lines. The behavior under test
  is the same.

## Open issues

- Only `names-path` and `names-<vocab>` use `BodyLine` so far. The fence reader and the fence check in later tasks must
  use the same `fileLine` helper (or the same arithmetic) so every doc finding counts lines alike.
- A `Doc` assembled without `Load` has `BodyLine == 0`, which `fileLine` treats as "no offset". Keep that guard if the
  helper moves.

## Next-phase notes

- `markdown.Fences` does not exist yet; this task touched only `internal/docs` and its tests.
- `docs lint` and `go test ./...` are clean on this worktree.
