## Done

- Added `orchestrate.RunHeader`, which returns the squash aggregate header: the most significant type, the shared scope, and the breaking flag, with path types applied and the auto-close checkpoint skipped.
- Added `change.PRHeader` and `change.PRTitleTyped`, and wired `renderPRForRevision` to prefix the ADR/proposal title with the run's aggregate header.
- Documented the typed-title rule in the publish section of `docs/reference/commands.md`.
- Added unit tests for `RunHeader` and `PRTitleTyped`, plus a publish render test covering a typed run, an untyped run, and a nil run.

## Deviations

- `change` cannot import `orchestrate` because `orchestrate` already imports `change`, so `PRTitleTyped` takes a small `change.PRHeader` and `publish` converts the exported `orchestrate.Header` into it.
- The existing publish integration test now expects `docs: Rate limit API`, because its checkpoints only touch Markdown files and path typing makes the run typed.
- To stay under the reference doc's line budget, the remote-push and stack-link sentences in the same paragraph were tightened without changing their rules.

## Open issues

None.

## Next-phase notes

None. This was the last task in the design.

## Commit

Type pull request titles from the run aggregate

Publish now prefixes a typed run's PR title with the squash aggregate so the forge shows the same type and scope as the commits. Untyped runs keep the plain ADR or proposal title.
