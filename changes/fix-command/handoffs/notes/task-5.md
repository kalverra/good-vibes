# Task 5: Reach upgraded hooks and teach the skills

## Done

- Added `hookNotices`, which reads `lefthook.yml`, `.lefthook.yml`, `.pre-commit-config.yaml`, and `.husky/pre-commit`.
  A file that runs `good-vibes check` without `good-vibes fix` gets one line naming the file and its
  `good-vibes hooks print <manager>` command; `update` writes nothing.
- `init` now ends with `Optional: good-vibes hooks print`, and the `update` help text explains the notice and that the
  file stays untouched.
- The implement, docs, propose, and design skills run `good-vibes fix` before `good-vibes check <slug>` and leave
  `docs/llms.txt` to it. The configure skill says the built-in `gv-fix` step owns Markdown and the docs index, so it must
  not add a second fixer.
- Tests cover all four manager file paths, a file that already runs `fix`, a foreign manager file, a repo with no
  manager file, and byte-for-byte survival of every project-owned file, including a stale hook. A template test pins the
  skill order and the index hand-off.
- Docs: the `init` and `update` paragraphs of `docs/reference/commands.md`. The repo's own `.agents/skills` copies were
  refreshed through `good-vibes update`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `hookNotices` matches the literal commands `good-vibes check` and `good-vibes fix`. A future wrapper that hides either
  command inside another tool will need a broader match.
- Phase 3 still owns `fix.IsDerived` and the merge-time regeneration; this task leaves the `Stager` derived set on the
  index step's written paths.
- The `update` notice keeps saying `fix --fast --stage` before `check --fast`; the hook template test still pins that
  order.

## Commit

Warn when update finds a stale hook

An upgraded repo could keep a hook that ran only the read-only check, so a commit missed the fix step. Update now names
the manager and its print command without editing the file, and the lifecycle skills run fix before check and leave the
docs index to it.
