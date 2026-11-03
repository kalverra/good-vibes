# Design: E2E smoke change

## Context

This variant breaks the TODO grammar. `implement` should refuse to start and name the phase that has no tasks.

## Approach

Same fixture as `design.md`, with the tasks removed from phase 1.

## Verification

Check scratch file creation, edits, and deletion under `tmp/e2e`.

## Risks

- None. This file is only installed by `reset.sh broken`.

## TODO

### Phase 1: Write a scratch file

### Phase 2: Edit and remove the scratch file

- [ ] Append a second line `phase 2 reached` to `tmp/e2e/hello.txt`
- [ ] Delete `tmp/e2e/hello.txt` and confirm `tmp/e2e` is empty
- [ ] Docs: none (E2E fixture; no product behavior changes)
