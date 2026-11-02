# Design: E2E smoke change

## Context

This change exists only for testing `good-vibes implement`. It has two phases, cheap tasks, and no product behavior.
Every task is safe to run in a scratch checkout and easy to undo with `reset.sh`.

## Approach

Phase 1 writes a file under `tmp/e2e`, reads it back, and leaves it for phase 2. Phase 2 edits that file, then deletes
it. The phases are short so a session finishes one quickly, and phase 2 starts from the phase-1 handoff.

## Verification

Check scratch file creation, edits, and deletion under `tmp/e2e`.

## Risks

- A session may run the repository test suite. Keep the tasks independent of Go code so the fixture still works when the
  tree is mid-change.
- A session may leave `tmp/e2e` behind. `reset.sh` removes it.

## TODO

### Phase 1: Write a scratch file

- [ ] Create `tmp/e2e/hello.txt` with the single line `hello from good-vibes`
- [ ] Read `tmp/e2e/hello.txt` back and confirm the line matches
- [ ] Docs: none (E2E fixture; no product behavior changes)

### Phase 2: Edit and remove the scratch file

- [ ] Append a second line `phase 2 reached` to `tmp/e2e/hello.txt`
- [ ] Delete `tmp/e2e/hello.txt` and confirm `tmp/e2e` is empty
- [ ] Docs: none (E2E fixture; no product behavior changes)
