## Done

- `docs/concepts/change-lifecycle.md` now says the PR body opens with the proposal, design, and ADR links and closes with the provenance trailers.
- `docs/reference/commands.md` describes the link line as opening the body, and says `pr` omits the links rather than a footer when no GitHub URL resolves.

## Deviations

None.

## Open issues

- The docs still describe each link as a permalink to a path's last non-deleted commit. Phase 2 changes that resolution to prefer the live default branch, so its task must rewrite these passages.

## Next-phase notes

- Both docs now match the links-first, trailers-last renderer contract; nothing else under `docs/` describes the PR body footer.
- ADRs in `docs/decisions/` still use the old "footer" wording. Leave them as history.

## Commit

Say the PR body opens with its links
The renderer moved the link line above Intent, so the two living docs that describe the body now name it first instead of calling it a footer.
