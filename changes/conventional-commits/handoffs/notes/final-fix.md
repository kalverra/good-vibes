# Final fix

Three reviewer issues touched the change's core rules. All gate checks pass from source: `go run ./cmd/good-vibes fix
--no-checks`, `go test -race ./...`, `docs generate --check`, `docs names`, and `docs fences`. `docs lint` is clean
apart from the expected open-review warning.

## What changed

- **The real close commit is typed.** `closing.Prepare` now writes `docs: close <slug> into ADR` as the auto-close
  checkpoint subject, so a close diff outside the class table keeps the docs type instead of falling back to an untyped
  subject. The lower-case default in `closeCommitMessage` stays as a safety net. `prepare_test.go`, the close
  checkpoint fixtures in `commit_test.go` and `land_test.go`, and `autoclose_test.go` follow. A new test pins the
  unclassifiable-diff case.
- **One changed-paths reader.** `Repo.ChangedPaths` is the only `diff-tree` call. `Worktree.ChangedBetweenTrees` and
  `Worktree.ChangedPaths` both delegate to it, so a replay and a lane cannot disagree. Their duplicate tests collapse
  into the existing two-tree test.
- **One squash aggregate.** `squashAggregate` computes the effective headers, skips the close, aggregates, and returns
  the lifted breaking footers. `RunHeader` and `squashPlans` both call it, so the pull request title and the squash
  subject cannot drift. `markAggregateBreaking` holds the untyped-breaking fallback that the phase and squash paths
  shared by copy.

## Commit

Type the real close commit and unify aggregates

The auto-close checkpoint's subject never carried the new docs type, so a close diff outside the class table left the
commit untyped. The squash header and the changed-paths read now each have one implementation, so the PR title cannot
drift from the squash subject.
