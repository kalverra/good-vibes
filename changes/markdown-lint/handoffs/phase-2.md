# Phase 2: Blank line after front matter

## Done

- `frontmatter.Join` writes a blank line between the closing delimiter and the body, unless the body already starts with
  one. `RenderDecision` therefore emits lint-clean ADRs without changes of its own.
- `frontmatter.Split` treats one blank line after the closing delimiter as a separator and leaves it out of the body, so
  a split/join round trip is still byte-for-byte. LF and CRLF are both handled.
- Tests cover the separator in both line endings and the round trip.
- Every template already had the blank line from the Phase 1 `rumdl fmt` pass. The goldens confirm the rendered output
  keeps it.
- The design skill and its embedded copy now say to keep each TODO task on one line under 120 columns.
- `docs/reference/doc-front-matter.md` documents the blank line.
- `go test ./...`, `rumdl check .`, and `good-vibes docs lint` pass.

## Deviations

- The design said to add the blank line to the templates by hand. The corpus pass had already done it, so only
  verification was left.
- `frontmatter.Join` gained a guard against a body that already starts with a blank line. Without it, loading a file and
  saving it added a second blank line, and `TestProposalRoundTrip` caught it. `Split` now drops the separator for the
  same reason.

## Open issues

- `frontmatter.Split` collapses one separator blank line. A document that deliberately starts its body with a blank line
  keeps only the extra ones.
- Long design tasks are still silently shortened by reflow. The skill now warns, but nothing enforces it.

## Files touched

- `internal/frontmatter/frontmatter.go`, `internal/frontmatter/frontmatter_test.go`
- `.agents/skills/design/SKILL.md`, `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/testdata/golden/**`
- `docs/reference/doc-front-matter.md`
- `changes/markdown-lint/design.md`

## Next-phase notes

- Phase 3 adds the hook and CI. The hook must pass explicit staged files, and rumdl still finds `rumdl.toml` from the
  repo root when run there.
- The markdown guide should repeat the one-line task rule, because that is where a design author will look.
