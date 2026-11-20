## Done

- Updated `docs/concepts/change-lifecycle.md` (`## Drafting a PR body`) to describe diagram-first `## Changes` rendering from `Overview` (with `Decision` fallback), removal of `"Touched areas"`, SSH host alias resolution via `ssh -G`, `gh repo view` fallback, last non-deleted commit permalinks, and `pr` omitting `Docs:` when no GitHub URL resolves.
- Updated `docs/reference/commands.md` (`### Pull requests`) to document `pr-body` section structure, `"Touched areas"` omission, SSH-alias and `gh repo view` permalink resolution, and offline vs. `pr` fallback behavior.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All Phase 3 tasks and living docs are complete.

## Commit

Document PR body format and permalink resolution

Living docs needed to reflect the diagram-first PR body layout, removal of Touched areas, and SSH-alias / gh fallback permalink resolution introduced in this change. Keeping the concept and command reference docs aligned prevents drift between the rendered PR output and user-facing documentation.
