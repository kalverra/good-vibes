# Task 4: Stage fix writes in the hooks

## Done

- Added `fix.Stager`, which records unstaged edits before a run and stages the writes it may take: a derived
  file, or a path that was already staged or clean. It leaves a partially staged file alone, prints `left unstaged`, and
  keeps both sides of a moved ADR out when the source held unstaged work.
- Added `gitx.StagedFiles`, `gitx.UnstagedFiles`, and `gitx.StagePaths`. `fix --stage` now scopes the Markdown and
  configured-fixer steps to the staged set through `changedPaths`.
- Changed all three hook snippets to run `good-vibes fix --fast --stage` before `good-vibes check --fast`, replacing the
  separate `rumdl check --fix` command because the fix step owns that rewrite and staging.
- Tests cover a clean write and a derived file staged while an unstaged edit is left, both sides of a clean move staged,
  both sides of an unstaged move left, and every snippet ordering fix before the fast check.
- Docs: updated `What runs when` and the Markdown paragraph in `docs/guides/git-hooks.md`, the matching Markdown guide
  bullets, and the `fix` and `hooks print` paragraphs in `docs/reference/commands.md`.

## Deviations

- Staging lives in a `fix.Stager` created before `Run`, not in `Options.Stage`. It needs a pre-run snapshot of unstaged
  edits, and only the `adr-folders` step knows which new path pairs with a removed one.
- The derived set for staging is the `index` step's written paths, because `fix.IsDerived` arrives in Phase 3. The two
  must agree once that phase lands.
- The snippets drop their standalone `rumdl check --fix` line. `fix --fast --stage` runs the same rumdl pass over the
  staged set and stages the result, so keeping both would run the formatter twice.

## Open issues

None.

## Next-phase notes

- Task 5 should treat the lefthook commands `good-vibes-fix` and `good-vibes-check` as the managed hook shape when it
  detects a file that runs `good-vibes check` without `good-vibes fix`.
- The `update` notice and the hook snippets must keep saying `fix --fast --stage` before `check --fast`; the template
  test pins the order and the absence of the old rumdl line.
- Phase 3 should replace the `index`-step derived set in `Stager.Stage` with `fix.IsDerived` so both rules share one
  predicate.

## Commit

Stage fix writes and run fix in hooks

A pre-commit hook must repair Markdown and derived docs before the check reads them, without sweeping a partial stage
into the commit. The fix command now stages only its safe writes, and each hook snippet runs it ahead of the fast check.
