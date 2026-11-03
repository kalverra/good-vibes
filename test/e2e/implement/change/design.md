# Design: E2E smoke change

## Context

This change exists only for testing `good-vibes implement`. It has a two-lane parallel group, cheap tasks, and no
product behavior. Every task is safe to run in a scratch checkout and easy to undo with `reset.sh`.

## Approach

Phase 1 writes `tmp/e2e/hello.txt`, and phase 2 writes `tmp/e2e/second.txt`. The lanes touch different files, so
`teams = 2` runs both at once and lands them in design order. With the default `teams = 1` the phases run one after
another, and phase 2 starts from the phase-1 handoff.

## Verification

Check scratch file creation and reads under `tmp/e2e`.

## Risks

- A session may run the repository test suite. Keep the tasks independent of Go code so the fixture still works when the
  tree is mid-change.
- Both lanes write under `tmp/e2e`, so keep new tasks on separate files to keep landing conflict-free.
- A session may leave `tmp/e2e` behind. `reset.sh` removes it.

## TODO

### Phase 1: Write a scratch file

Parallel: scratch

- [ ] Create `tmp/e2e/hello.txt` with the single line `hello from good-vibes`
- [ ] Read `tmp/e2e/hello.txt` back and confirm the line matches
- [ ] Docs: none (E2E fixture; no product behavior changes)

### Phase 2: Write a second scratch file

Parallel: scratch

- [ ] Create `tmp/e2e/second.txt` with the single line `second lane reached`
- [ ] Read `tmp/e2e/second.txt` back and confirm the line matches
- [ ] Docs: none (E2E fixture; no product behavior changes)
