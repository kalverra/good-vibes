# Phase 2: Phase 2: List the docs a diff touches

## Done

### Task 2: Add `Scan.Impact`, `gitx.Repo.ChangedFrom`, and `good-vibes docs impact [--base <ref>]`; run `good-vibes docs generate` so `docs/reference/commands.md` lists it, rewrite the session bullet of the Doc impact section in `docs/concepts/living-docs.md`, and add the **Impact list** term to `GLOSSARY.md`

- Added `docs.ImpactDoc` and `Scan.Impact(changed []string) []ImpactDoc` to `internal/docs/coverage.go`. It returns, sorted
  by `Rel`, the docs whose cleaned `covers` entries equal a changed path or contain one, skips decision docs, drops a doc
  the diff edited, and lists each hit entry with the changed paths under it.
- Added `gitx.Repo.ChangedFrom(base string) ([]string, error)`. An empty base compares the working tree with `HEAD`;
  a ref compares against that ref. It covers staged, unstaged, untracked, and deleted paths, trims the project prefix,
  and returns sorted unique paths. `GIT_OPTIONAL_LOCKS=0` and `ls-files --full-name` keep it read-only and make both
  sources repo-relative.
- Added `good-vibes docs impact [--base <ref>]`. It prints one tabwriter line per doc as
  `rel  entry: path, path`, then `N docs to check`; it prints `no docs to check` when the list is empty and fails
  outside a git repository.
- Ran `good-vibes docs generate`, which added the command row to `docs/reference/commands.md`.
- Rewrote the session bullet of the **Doc impact** section in `docs/concepts/living-docs.md` and added the **Impact
  list** term to `GLOSSARY.md`.
- Added tests for the impact matrix, entry cleaning, `ChangedFrom` (default, `--base`, project prefix, untouched index,
  not a repo), and the CLI (default, untracked file, edited doc drop-off, `--base`, outside a repo).

### Task 3: Point the `implement` skill's handoff docs step and the `docs` skill's find step at `good-vibes docs impact`, with `docs/llms.txt` summaries as the fallback for docs with no `covers`, and the handoff's per-doc `updated` or `still true` line, in both `internal/templates/files/skills/` and `.agents/skills/`; refresh the template golden files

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

### Task 2

- None. The implementation follows the design's signatures, skip rules, and output shape.

### Task 3

- None. The task names both skill copies and the golden files, and all three pairs stay byte-identical.

## Open issues

### Task 2

- No doc in this repo has `covers` yet, so `good-vibes docs impact` prints `no docs to check` here until the phase that
  maps the docs adds the entries.
- The run-side flow in the **Doc impact** section still describes the docs map and the docs the run touched. The next
  phase owns the final reviewer's `.ImpactDocs` prompt, the `## Docs checked` verdict, and that bullet.
- `docs/reference/commands.md` has only the generated table row for `docs impact`. A prose paragraph for the command
  belongs with the skills and reference docs the later phases touch.
- In a repository whose `HEAD` is unborn, `ChangedFrom("")` returns git's `ambiguous argument 'HEAD'` error. The design
  did not name this case, and a session normally has a commit to compare against.

### Task 3

- The `close` skill still says nothing about `done` carrying `## Docs checked` into the ADR. Phase 5 owns that edit.
- `docs/reference/commands.md` still has only the generated table row for `docs impact`; the later docs phases add its
  prose.

## Next-phase notes

### Task 2

- Use `ImpactDoc.Entries` and `.Changed` directly in the final reviewer prompt; both are cleaned project-relative
  paths, `Entries` keeps front matter order, and `Changed` is sorted.
- `pathUnder(rel, entry)` in `coverage.go` is the shared prefix test; `changedUnder` now calls it, and `Impact` uses it
  for every entry/path comparison.
- The CLI's `impactDetail` formats an entry as `<entry>: <paths under it>` and uses the entry's base name for a direct
  file hit. Reuse that wording if the prompt or summary renders the list for a person.
- `ChangedFrom` leaves `ChangedSince` alone, so the run side still stages the tree through `Worktree.ChangedSince`.
  That call already returns `[]string`, which is what `Scan.Impact` takes, so `finalDocs` can pass it straight through.

### Task 3

- Keep the three copies in step. After editing a skill, copy it to `.agents/skills/<name>/SKILL.md` and
  `internal/templates/testdata/golden/skills/<name>/SKILL.md`, then run `go test ./internal/templates/`. The golden test
  compares rendered templates byte for byte, and `TestTemplatesPassMarkdownLint` rejects any line over 120 characters.
- The handoff line is deliberately per doc and two-valued (`updated` or `still true: <why>`), matching what the final
  reviewer will record as `## Docs checked` in Phase 4 and 5. Keep the wording in step with those phases if they change
  the verdict shape.

## Files touched

- `.agents/skills/docs/SKILL.md`
- `.agents/skills/implement/SKILL.md`
- `GLOSSARY.md`
- `docs/concepts/living-docs.md`
- `docs/reference/commands.md`
- `internal/cli/cli_test.go`
- `internal/cli/docs_cmds.go`
- `internal/docs/coverage.go`
- `internal/docs/coverage_test.go`
- `internal/gitx/gitx.go`
- `internal/gitx/gitx_test.go`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/files/skills/implement/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/implement/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: test 41.9s; skipped: lint (no matching files), mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
