# Task 2 notes

## Done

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

## Deviations

- None. The implementation follows the design's signatures, skip rules, and output shape.

## Open issues

- No doc in this repo has `covers` yet, so `good-vibes docs impact` prints `no docs to check` here until the phase that
  maps the docs adds the entries.
- The run-side flow in the **Doc impact** section still describes the docs map and the docs the run touched. The next
  phase owns the final reviewer's `.ImpactDocs` prompt, the `## Docs checked` verdict, and that bullet.
- `docs/reference/commands.md` has only the generated table row for `docs impact`. A prose paragraph for the command
  belongs with the skills and reference docs the later phases touch.
- In a repository whose `HEAD` is unborn, `ChangedFrom("")` returns git's `ambiguous argument 'HEAD'` error. The design
  did not name this case, and a session normally has a commit to compare against.

## Next-phase notes

- Use `ImpactDoc.Entries` and `.Changed` directly in the final reviewer prompt; both are cleaned project-relative
  paths, `Entries` keeps front matter order, and `Changed` is sorted.
- `pathUnder(rel, entry)` in `coverage.go` is the shared prefix test; `changedUnder` now calls it, and `Impact` uses it
  for every entry/path comparison.
- The CLI's `impactDetail` formats an entry as `<entry>: <paths under it>` and uses the entry's base name for a direct
  file hit. Reuse that wording if the prompt or summary renders the list for a person.
- `ChangedFrom` leaves `ChangedSince` alone, so the run side still stages the tree through `Worktree.ChangedSince`.
  That call already returns `[]string`, which is what `Scan.Impact` takes, so `finalDocs` can pass it straight through.
