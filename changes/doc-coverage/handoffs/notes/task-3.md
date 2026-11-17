# Task 3 notes

## Done

- Rewrote step 5 of the `implement` skill so it runs `good-vibes docs impact --base <the commit the phase started
  from>`, updates each listed doc, falls back to `docs/llms.txt` summaries for docs with no `covers`, and notes each
  checked doc in the handoff's **Done** section as `updated` or `still true: <why>`. The **Done** bullet in step 6
  repeats that shape.
- Rewrote step 2 of the `docs` skill so it finds docs with `good-vibes docs impact` (`--base <ref>` for an older
  commit), judges every listed doc, and uses `docs/llms.txt` summaries only for docs without `covers`.
- Applied the same edits to `internal/templates/files/skills/`, `.agents/skills/`, and
  `internal/templates/testdata/golden/skills/`.
- Wrapped the new prose to the repo's 120-column Markdown limit after `rumdl` caught two lines; the template lint test
  now passes.

## Deviations

- None. The task names both skill copies and the golden files, and all three pairs stay byte-identical.

## Open issues

- The `close` skill still says nothing about `done` carrying `## Docs checked` into the ADR. Phase 5 owns that edit.
- `docs/reference/commands.md` still has only the generated table row for `docs impact`; the later docs phases add its
  prose.

## Next-phase notes

- Keep the three copies in step. After editing a skill, copy it to `.agents/skills/<name>/SKILL.md` and
  `internal/templates/testdata/golden/skills/<name>/SKILL.md`, then run `go test ./internal/templates/`. The golden test
  compares rendered templates byte for byte, and `TestTemplatesPassMarkdownLint` rejects any line over 120 characters.
- The handoff line is deliberately per doc and two-valued (`updated` or `still true: <why>`), matching what the final
  reviewer will record as `## Docs checked` in Phase 4 and 5. Keep the wording in step with those phases if they change
  the verdict shape.
