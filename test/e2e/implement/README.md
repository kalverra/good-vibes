# implement E2E fixture

`good-vibes implement` does not read a `TODO.md`. It reads `changes/<slug>/design.md` and takes tasks from the `## TODO`
section:

- `### Phase N: name` starts a phase.
- `- [ ] task` and `- [x] task` are the tasks, in order.
- A `Docs:` task is optional; add one when a phase changes docs.

For a real example, `changes/herdr-app/design.md` has phases 2 and 3 open.

This folder is a fake change for interactive test sessions. It has two cheap phases in one two-lane parallel group and
never touches product code. With `implement.teams = 2` the phases run at the same time in separate worktrees; with the
default `teams = 1` they run one after another. The installed copy at `changes/e2e-smoke` and its scratch output at
`tmp/e2e` are ignored by git.

## Interactive session

```sh
mise run test:implement
```

That builds from the current source, installs the `open` fixture, and starts the selected harness on
`changes/e2e-smoke`. The fixture stays installed so you can inspect the ticks, handoff, and status afterward.

Pass flags through to `implement` after `--`:

```sh
mise run test:implement -- --harness claude
mise run test:implement -- --print
```

The script is `test/e2e/implement/session.sh`; you can run it directly with the same arguments.

## Reset and variants

```sh
./test/e2e/implement/reset.sh          # phase 1 open (default)
./test/e2e/implement/reset.sh done     # every task ticked
./test/e2e/implement/reset.sh broken   # a phase with no tasks
```

The script writes `changes/e2e-smoke` and removes `tmp/e2e`. Run it again to start over. Remove the fixture with:

```sh
rm -rf changes/e2e-smoke tmp/e2e
```

| Variant | Expected result |
|---|---|
| `open` (default) | `implement` picks Phase 1 and says this is the first session |
| `done` | refuses with `all tasks in "e2e-smoke" are done` |
| `broken` | refuses and names the phase with no tasks |

After a real session finishes Phase 1, running `implement` again picks Phase 2 and includes the phase-1 handoff in the
prompt.

## Go E2E test

`implement_test.go` is the end-to-end Go test. It builds the CLI, installs the fixture in a temp project, and runs
`implement` as a subprocess through the generic harness. The in-process CLI tests inject a fake adapter, so this is the
only test that covers config loading, the command line, and `exec`.

It is gated behind the `e2e` build tag, so `go test ./...` and the pre-push hook never build the binary:

```sh
mise run test:implement:e2e

# or directly
go test -tags=e2e ./test/e2e/implement
```

`golangci-lint` is configured with the `e2e` tag, so the file is still linted during normal runs.
